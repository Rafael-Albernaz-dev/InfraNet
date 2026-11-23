import type { SessionIdentity } from '../../shared/session-identity';
import { useEffect, useRef, useState } from 'react';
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

export function usePingWindow(p: PingWindowTarget) {
  const [generation, setGeneration] = useState(0);
  const stopRequest = useRef<(() => Promise<PPResult>) | undefined>(undefined);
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
    let cancelled = false;
    let timer: ReturnType<typeof setTimeout> | undefined;
    const operation = crypto.randomUUID();
    let job = '';
    const stop = () =>
      job
        ? pppoeReadAPI.cancel(profile, activation, job)
        : pppoeReadAPI.cancelOperation(
            profile,
            activation,
            deviceId,
            operation,
          );
    stopRequest.current = stop;
    async function poll() {
      try {
        const response = await pppoeReadAPI.status(profile, activation, job);
        if (cancelled) return;
        if (response.code !== 'OK')
          throw new Error(diagnosticMessage(response.code, Boolean(pingAP)));
        const status = response.data?.job;
        setState(pingPollState(response, Boolean(pingAP)));
        if (status?.state === 'RUNNING')
          timer = setTimeout(() => void poll(), 500);
      } catch (error) {
        if (!cancelled) setState({ error: String(error) });
        await stop().catch(() => undefined);
      }
    }
    async function start() {
      try {
        const response = await startPing(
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
          operation,
        );
        job = response.data?.job?.id || '';
        if (cancelled) {
          await stop().catch(() => undefined);
          return;
        }
        if (response.code !== 'OK' || !job)
          throw new Error(diagnosticMessage(response.code, Boolean(pingAP)));
        await poll();
      } catch (error) {
        if (!cancelled) setState({ error: String(error) });
        await stop().catch(() => undefined);
      }
    }
    void start();
    return () => {
      cancelled = true;
      clearTimeout(timer);
      void stop().catch(() => undefined);
    };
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
    stop: () => stopRequest.current?.(),
    resume: () => {
      setState({});
      setGeneration((v) => v + 1);
    },
  };
}
