import { useEffect, useRef } from 'react';
import { createReadLifecycle, type ReadContext } from './pppoe-read-lifecycle';
import { initialReadState } from './pppoe-read-machine';
import type { PPReadPanelProps } from './pppoe-read-props';
import { cancelAbandoned } from './pppoe-read-cancel';
function readLifetime(
  c: ReadContext,
  profile: string,
  activation: string,
  deviceId: string,
) {
  const l = c.life.current;
  l.disposed = false;
  return () => {
    l.disposed = true;
    l.automaticStarted = false;
    clearTimeout(l.renewalTimer);
    l.renewalTimer = undefined;
    clearTimeout(l.pollTimer);
    l.generation++;
    const id = l.activeJob || l.privateJob,
      op = l.operation;
    l.activeJob = '';
    l.privateJob = '';
    l.operation = '';
    if (id || op)
      void cancelAbandoned({ profile, activation, deviceId }, id, op);
  };
}
function renewReadLifetime(c: ReadContext, sameTarget: boolean) {
  const { generation, hidden } = c.life.current;
  c.life.current = { ...createReadLifecycle(), generation, hidden };
  const result = sameTarget ? c.state.current.result : undefined;
  c.send({
    type: 'metadata',
    values: { ...initialReadState, result, awaitingSample: Boolean(result) },
  });
}

export function useReadLifetime(c: ReadContext, p: PPReadPanelProps) {
  const {
    profile,
    activation,
    device: { id: deviceId },
  } = p;
  const scope = useRef<{ profile: string; deviceId: string } | null>(null);
  useEffect(() => {
    const previous = scope.current;
    if (previous)
      renewReadLifetime(
        c,
        previous.profile === profile && previous.deviceId === deviceId,
      );
    scope.current = { profile, deviceId };
    return readLifetime(c, profile, activation, deviceId);
  }, [c, profile, activation, deviceId]);
}
