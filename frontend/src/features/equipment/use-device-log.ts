import { useCallback, useEffect, useRef, useState } from 'react';
import type { RefObject } from 'react';
import {
  deviceLogAPI,
  type DeviceLogInput,
  type DeviceLogResult,
  type LogPeriod,
} from '../../platform/wails/presentation';
import {
  equipmentMessage,
  sshContactMessages,
  type Device,
} from './equipment-api';
import { DEVICE_LOG_PAGE_LIMIT } from './device-log-format';
import { RadioCodes, RadioRoles } from './radio-contract';

const LIST_REFRESH_MS = 10_000;
const CPE_READ_MS = 60_000;

export type DeviceLogHookInput = {
  profile: string;
  activation: string;
  device: Device;
  connected: boolean;
  category: string;
  problems: boolean;
  period: LogPeriod;
  offset: number;
  container: HTMLDivElement | null;
};

type LogEntry = {
  scope: string;
  queryKey: string;
  result: DeviceLogResult;
};

type FeedbackEntry = {
  scope: string;
  text: string;
  error: boolean;
};

function buildLogInput(
  deviceId: string,
  category: string,
  problems: boolean,
  period: LogPeriod,
  offset?: number,
): DeviceLogInput {
  const input: DeviceLogInput = { device_id: deviceId, period };
  if (category) input.category = category;
  if (problems) input.problems = true;
  if (offset !== undefined) {
    input.limit = DEVICE_LOG_PAGE_LIMIT;
    if (offset > 0) input.offset = offset;
  }
  return input;
}

function sameScope(
  res: DeviceLogResult,
  profile: string,
  activation: string,
): boolean {
  if (res.code !== 'OK') return true;
  return res.profile_id === profile && res.activation_id === activation;
}

function usePeriodicTrigger(
  active: boolean,
  intervalMs: number,
  container: HTMLDivElement | null,
  onTick: () => void,
) {
  useEffect(() => {
    if (!active) return;
    const ownerDoc = container?.ownerDocument;
    const run = () => {
      if (ownerDoc?.visibilityState !== 'hidden') onTick();
    };
    const id = setInterval(run, intervalMs);
    ownerDoc?.addEventListener('visibilitychange', run);
    return () => {
      clearInterval(id);
      ownerDoc?.removeEventListener('visibilitychange', run);
    };
  }, [active, intervalMs, container, onTick]);
}

function useCpeOnDemandRead(p: {
  enabled: boolean;
  profile: string;
  activation: string;
  deviceId: string;
  scope: string;
  container: HTMLDivElement | null;
  onUpdated: () => void;
}) {
  const {
    enabled,
    profile,
    activation,
    deviceId,
    scope,
    container,
    onUpdated,
  } = p;
  const [notice, setNotice] = useState<{ scope: string; code: string }>();
  const busyRef = useRef(false);
  const aliveRef = useRef(true);

  const readNow = useCallback(() => {
    if (!enabled || busyRef.current) return;
    busyRef.current = true;
    void deviceLogAPI
      .read(profile, activation, deviceId)
      .then((res) => {
        if (!aliveRef.current) return;
        if (res.code === 'OK') {
          setNotice(undefined);
          onUpdated();
          return;
        }
        setNotice({ scope, code: res.code });
      })
      .catch(() => {
        if (!aliveRef.current) return;
        setNotice({ scope, code: 'SERVICE_UNAVAILABLE' });
      })
      .finally(() => {
        busyRef.current = false;
      });
  }, [enabled, profile, activation, deviceId, scope, onUpdated]);

  useEffect(() => {
    aliveRef.current = true;
    if (enabled) readNow();
    return () => {
      aliveRef.current = false;
      busyRef.current = false;
    };
  }, [enabled, readNow]);

  usePeriodicTrigger(enabled, CPE_READ_MS, container, readNow);

  return notice?.scope === scope ? notice.code : '';
}

function cpeLogNotice(readCode: string, attemptCode = '') {
  if (!readCode) return '';
  if (readCode === RadioCodes.UNSUPPORTED)
    return 'A coleta de log ainda não está disponível para esta família de CPE. As linhas salvas continuam disponíveis.';
  const cause =
    readCode === 'TRUST_REQUIRED' &&
    Object.hasOwn(sshContactMessages, attemptCode)
      ? attemptCode
      : readCode;
  return `Não foi possível ler o log da CPE agora (${equipmentMessage(cause)}). Mostrando as linhas salvas.`;
}

function useLogListEffect(p: {
  profile: string;
  activation: string;
  deviceId: string;
  category: string;
  problems: boolean;
  period: LogPeriod;
  offset: number;
  scope: string;
  queryKey: string;
  reload: number;
  inFlightRef: RefObject<boolean>;
  onResult: (entry: LogEntry, ok: boolean) => void;
}) {
  const {
    profile,
    activation,
    deviceId,
    category,
    problems,
    period,
    offset,
    scope,
    queryKey,
    reload,
    inFlightRef,
    onResult,
  } = p;
  useEffect(() => {
    if (!profile || !deviceId) return;
    let alive = true;
    inFlightRef.current = true;
    const req = buildLogInput(deviceId, category, problems, period, offset);
    void deviceLogAPI
      .list(profile, activation, req)
      .then((result) => {
        if (!alive || !sameScope(result, profile, activation)) return;
        onResult(
          { scope, queryKey, result },
          result.code === 'OK' && Boolean(result.data),
        );
      })
      .catch(() => {
        if (!alive) return;
        onResult(
          {
            scope,
            queryKey,
            result: {
              code: 'SERVICE_UNAVAILABLE',
              profile_id: profile,
              activation_id: activation,
            },
          },
          false,
        );
      })
      .finally(() => {
        if (alive) inFlightRef.current = false;
      });
    return () => {
      alive = false;
      inFlightRef.current = false;
    };
  }, [
    profile,
    activation,
    deviceId,
    category,
    problems,
    period,
    offset,
    scope,
    queryKey,
    reload,
    inFlightRef,
    onResult,
  ]);
}

function useLogExport(p: {
  profile: string;
  activation: string;
  deviceId: string;
  category: string;
  problems: boolean;
  period: LogPeriod;
  scope: string;
}) {
  const [exporting, setExporting] = useState(false);
  const [feedback, setFeedback] = useState<FeedbackEntry>();

  const onExport = useCallback(async () => {
    setExporting(true);
    setFeedback(undefined);
    try {
      const req = buildLogInput(p.deviceId, p.category, p.problems, p.period);
      const code = await deviceLogAPI.export(p.profile, p.activation, req);
      if (!code || code === 'EXPORT_CANCELLED' || code === 'CANCELLED') return;
      if (code === 'OK') {
        setFeedback({ scope: p.scope, text: 'Arquivo salvo.', error: false });
      } else {
        setFeedback({
          scope: p.scope,
          text: `Não foi possível exportar: ${code}`,
          error: true,
        });
      }
    } catch {
      setFeedback({
        scope: p.scope,
        text: 'Serviço indisponível. Tente novamente.',
        error: true,
      });
    } finally {
      setExporting(false);
    }
  }, [
    p.profile,
    p.activation,
    p.deviceId,
    p.category,
    p.problems,
    p.period,
    p.scope,
  ]);

  return {
    exporting,
    exportFeedback: feedback?.scope === p.scope ? feedback : undefined,
    onExport,
  };
}

export function useDeviceLog(p: DeviceLogHookInput) {
  const [reload, setReload] = useState(0);
  const [stored, setStored] = useState<LogEntry>();
  const [lastValid, setLastValid] = useState<LogEntry>();
  const inFlightRef = useRef(false);
  const scope = `${p.profile}|${p.activation}|${p.device.id}`;
  const queryKey = [
    scope,
    p.category,
    p.problems ? '1' : '0',
    p.period,
    p.offset,
  ].join('|');

  const retry = useCallback(() => setReload((n) => n + 1), []);
  const tick = useCallback(() => {
    if (!inFlightRef.current) setReload((n) => n + 1);
  }, []);
  const onResult = useCallback((entry: LogEntry, ok: boolean) => {
    setStored(entry);
    if (ok) setLastValid(entry);
  }, []);

  usePeriodicTrigger(
    p.connected && Boolean(p.profile) && Boolean(p.device.id),
    LIST_REFRESH_MS,
    p.container,
    tick,
  );
  useLogListEffect({
    profile: p.profile,
    activation: p.activation,
    deviceId: p.device.id,
    category: p.category,
    problems: p.problems,
    period: p.period,
    offset: p.offset,
    scope,
    queryKey,
    reload,
    inFlightRef,
    onResult,
  });

  const cpeEnabled =
    p.device.role === RadioRoles.cpe &&
    p.connected &&
    Boolean(p.device.active) &&
    Boolean(p.profile);
  const cpeReadCode = useCpeOnDemandRead({
    enabled: cpeEnabled,
    profile: p.profile,
    activation: p.activation,
    deviceId: p.device.id,
    scope,
    container: p.container,
    onUpdated: retry,
  });

  const exporter = useLogExport({
    profile: p.profile,
    activation: p.activation,
    deviceId: p.device.id,
    category: p.category,
    problems: p.problems,
    period: p.period,
    scope,
  });

  return {
    current: stored?.queryKey === queryKey ? stored.result : undefined,
    previous: lastValid?.scope === scope ? lastValid.result : undefined,
    retry,
    cpeNotice: cpeLogNotice(cpeReadCode, p.device.last_attempt?.code),
    ...exporter,
  };
}
