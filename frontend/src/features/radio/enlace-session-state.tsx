import { useCallback, useState } from 'react';
import { useScreenRead } from '../../shared/hooks/use-screen-read';
import { isTransientRead } from '../../shared/read-retry';
import { radioAPI } from '../equipment/radio-api';
import type { EnlaceView } from '../equipment/radio-api';
import type { RadioLinkPanelProps } from './radio-link-props';
type EnlaceReading = {
  key: string;
  view?: EnlaceView;
  error?: string;
};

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
  const view = reply.data?.enlace;
  return view ? { key, view } : { key, error: 'SERVICE_UNAVAILABLE' };
}

function useEnlaceReading(
  p: RadioLinkPanelProps,
  key: string,
  revision: number,
) {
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
    scope: JSON.stringify([key, activation, observation, row, revision]),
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
      if (!r || isTransientRead(r.code) || r.code === 'SERVICE_UNAVAILABLE')
        return 'retry';
      const next = resolveEnlaceReply(key, p, r);
      setResult((last) =>
        next.error && last?.key === key && last.view ? last : next,
      );
    },
  });
  return { result, setResult, mount, readStatus };
}

export function useEnlaceSession(p: RadioLinkPanelProps) {
  const [revision, refresh] = useState(0);
  const { profile, activation, device, observation, row } = p;
  const key = JSON.stringify([
    profile,
    device.id,
    p.identity?.login || row,
    p.identity?.caller_id,
  ]);
  const { result, setResult, mount, readStatus } = useEnlaceReading(
    p,
    key,
    revision,
  );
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
