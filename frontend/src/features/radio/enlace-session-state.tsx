import { useCallback, useState } from 'react';
import {
  SCREEN_READ_DEADLINE_MS,
  useScreenRead,
} from '../../shared/hooks/use-screen-read';
import { radioAPI } from '../equipment/radio-api';
import type { EnlaceView } from '../equipment/radio-api';
import type { RadioLinkPanelProps } from './radio-link-props';
type EnlaceReading = {
  key: string;
  view?: EnlaceView;
  error?: string;
  waitingSince?: number;
};

function deferredEnlaceReading(
  previous: EnlaceReading | undefined,
  key: string,
): EnlaceReading {
  const current = previous?.key === key ? previous : undefined;
  if (current?.view || current?.error) return current;
  const now = performance.now();
  const waitingSince = current?.waitingSince ?? now;
  return now - waitingSince < SCREEN_READ_DEADLINE_MS
    ? { key, waitingSince }
    : { key, error: 'DEADLINE_EXCEEDED' };
}

function resolveEnlaceReply(
  key: string,
  panel: RadioLinkPanelProps,
  reply: Awaited<ReturnType<typeof radioAPI.enlace>> | undefined,
): EnlaceReading {
  if (!reply || reply.code !== 'OK') {
    return { key, error: reply?.code || 'SERVICE_UNAVAILABLE' };
  }
  if (
    reply.profile_id !== panel.profile ||
    reply.activation_id !== panel.activation
  ) {
    return { key, error: 'PROFILE_CHANGED' };
  }
  return { key, view: reply.data?.enlace };
}

function useEnlaceReading(p: RadioLinkPanelProps, key: string) {
  const [result, setResult] = useState<EnlaceReading>();
  const { profile, activation, device, observation, row, enlaceEntry } = p;
  const login = p.identity?.login;
  const caller = p.identity?.caller_id;
  const [doc, setDoc] = useState<Document>();
  const mount = useCallback((node: HTMLElement | null) => {
    if (node) setDoc(node.ownerDocument);
  }, []);
  const readStatus = useScreenRead({
    doc,
    enabled: Boolean(observation && row),
    scope: key,
    cadence: 2000,
    read: async (accept) => {
      const r = await radioAPI
        .enlace(profile, activation, {
          device_id: device.id,
          observation_id: observation,
          row_id: row,
          ...(enlaceEntry ? { enlace_entry: enlaceEntry } : {}),
          session_identity:
            login && caller ? { login, caller_id: caller } : undefined,
        })
        .catch(() => undefined);
      if (!accept()) return;
      if (r?.code === 'BUSY') {
        setResult((previous) => deferredEnlaceReading(previous, key));
      } else {
        setResult(resolveEnlaceReply(key, p, r));
      }
    },
  });
  return { result, setResult, mount, readStatus };
}

export function useEnlaceSession(p: RadioLinkPanelProps) {
  const [revision, refresh] = useState(0);
  const { profile, activation, device, observation, row } = p;
  const key = [profile, activation, device.id, observation, row, revision].join(
    '|',
  );
  const { result, setResult, mount, readStatus } = useEnlaceReading(p, key);
  async function confirm(ap: string) {
    try {
      const r = await radioAPI.confirmEnlace(profile, activation, {
        device_id: device.id,
        observation_id: observation,
        row_id: row,
        confirm_ap: ap,
        session_identity: p.identity,
      });
      if (
        r.code === 'OK' &&
        r.profile_id === profile &&
        r.activation_id === activation
      )
        refresh((n) => n + 1);
      else setResult({ key, error: r.code });
    } catch {
      setResult({ key, error: 'SERVICE_UNAVAILABLE' });
    }
  }

  return {
    view: result?.key === key ? result.view : undefined,
    error: result?.key === key ? result.error : undefined,
    mount,
    readStatus,
    confirm,
    refresh: () => refresh((n) => n + 1),
  };
}

export type EnlaceSessionState = Omit<
  ReturnType<typeof useEnlaceSession>,
  'mount'
>;
