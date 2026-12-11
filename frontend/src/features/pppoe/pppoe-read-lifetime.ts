import { useEffect } from 'react';
import type { ReadContext } from './pppoe-read-lifecycle';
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
export function useReadLifetime(c: ReadContext, p: PPReadPanelProps) {
  const {
    profile,
    activation,
    device: { id: deviceId },
  } = p;
  useEffect(
    () => readLifetime(c, profile, activation, deviceId),
    [c, profile, activation, deviceId],
  );
}
