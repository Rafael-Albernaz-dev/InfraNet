import type { SessionIdentity } from '../../shared/session-identity';
import { useEffect, useRef, useState } from 'react';
import type { Dispatch, SetStateAction } from 'react';
import { pppoeReadAPI } from '../../platform/wails/presentation';
import type { PPReadResult, PPResult } from '../../platform/wails/presentation';
import { diagnosticMessage } from './pppoe-diagnostic-message';

export type PingWindowTarget = {
  profile: string;
  activation: string;
  deviceId: string;
  revision: number;
  observation: string;
  row: string;
  pingAP?: string;
  identity?: SessionIdentity;
};

function startPing(p: PingWindowTarget, operation: string) {
  const { profile, activation, deviceId, revision, observation, row, pingAP } =
    p;
  if (pingAP)
    return pppoeReadAPI.startAP(profile, activation, {
      device_id: deviceId,
      revision,
      operation_id: operation,
      observation_id: observation,
      row_ids: [row],
      ping_ap_id: pingAP,
      session_identity: p.identity,
    });
  return pppoeReadAPI.start(
    profile,
    activation,
    deviceId,
    operation,
    'ping-window',
    observation,
    [row],
    revision,
  );
}
type PingWindowState = {
  result?: PPReadResult;
  error?: string;
  expired?: boolean;
};

function pingPollState(response: PPResult, fromAP: boolean) {
  const status = response.data?.job;
  const expired = status?.code === 'DEADLINE_EXCEEDED';
  return {
    result: response.data?.read,
    expired,
    error:
      status?.state === 'FAILED' && !expired
        ? diagnosticMessage(status.code, fromAP)
        : undefined,
  };
}

type PingWindowUpdates = {
  setState: Dispatch<SetStateAction<PingWindowState>>;
  closing: () => boolean;
  renew: () => void;
};

function runPingWindow(p: PingWindowTarget, updates: PingWindowUpdates) {
  const { profile, activation, deviceId, pingAP } = p;
  const { setState, renew, closing } = updates;
  let cancelled = false;
  let timer: ReturnType<typeof setTimeout> | undefined;
  const operation = crypto.randomUUID();
  let job = '';
  let finished = false;
  const cancelOperation = () =>
    pppoeReadAPI.cancelOperation(profile, activation, deviceId, operation);
  async function stop() {
    if (finished) return true;
    const result = job
      ? await pppoeReadAPI
          .cancel(profile, activation, job)
          .catch(() => undefined)
      : await cancelOperation();
    if (result?.code === 'OK') {
      finished = true;
      return true;
    }
    if (!pingAP || !job) return false;
    const stopped = await cancelOperation();
    finished = stopped.code === 'OK';
    return finished;
  }
  async function poll() {
    const response = await pppoeReadAPI.status(profile, activation, job);
    if (cancelled) return;
    if (response.code !== 'OK')
      throw new Error(diagnosticMessage(response.code, Boolean(pingAP)));
    const status = response.data?.job;
    if (status && status.state !== 'RUNNING') finished = true;
    const next = pingPollState(response, Boolean(pingAP));
    if (pingAP && next.expired && next.result?.rows.length && !closing()) {
      setState({ result: next.result });
      renew();
      return;
    }
    setState((previous) => ({
      ...next,
      result: next.result ?? previous.result,
    }));
    if (status?.state === 'RUNNING')
      timer = setTimeout(() => void poll().catch(fail), 500);
  }
  async function fail(error: unknown) {
    if (!cancelled)
      setState((previous) => ({ ...previous, error: String(error) }));
    await stop().catch(() => undefined);
  }
  async function start() {
    const response = await startPing(p, operation);
    job = response.data?.job?.id || '';
    if (cancelled) {
      finished = false;
      await stop().catch(() => undefined);
      return;
    }
    if (response.code !== 'OK' || !job)
      throw new Error(diagnosticMessage(response.code, Boolean(pingAP)));
    await poll();
  }
  if (!closing()) void start().catch(fail);
  return {
    stop,
    dispose: () => {
      cancelled = true;
      clearTimeout(timer);
      void stop().catch(() => undefined);
    },
  };
}

export function usePingWindow(p: PingWindowTarget) {
  const [generation, setGeneration] = useState(0);
  const stopRequest = useRef<(() => Promise<boolean>) | undefined>(undefined);
  const closing = useRef(false);
  const [state, setState] = useState<PingWindowState>({});
  const {
    profile,
    activation,
    deviceId,
    revision,
    observation,
    row,
    pingAP,
    identity,
  } = p;
  useEffect(() => {
    const current = runPingWindow(
      {
        profile,
        activation,
        deviceId,
        revision,
        observation,
        row,
        pingAP,
        identity,
      },
      {
        setState,
        closing: () => closing.current,
        renew: () => setGeneration((v) => v + 1),
      },
    );
    stopRequest.current = current.stop;
    return current.dispose;
  }, [
    profile,
    activation,
    deviceId,
    revision,
    observation,
    row,
    generation,
    pingAP,
    identity,
  ]);
  return {
    ...state,
    stop: () => {
      closing.current = true;
      return stopRequest.current?.();
    },
    resume: () => {
      closing.current = false;
      setState({});
      setGeneration((v) => v + 1);
    },
  };
}
