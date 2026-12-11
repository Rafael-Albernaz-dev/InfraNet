import type { PPRow } from '../../platform/wails/presentation';
import { useScreenRead } from '../../shared/hooks/use-screen-read';
import { useEffect, useRef } from 'react';
import type { usePPPoEState } from './pppoe-state';
import { pppoeAPI, type PPResult } from '../../platform/wails/presentation';
import { sessionsForLogin } from './session-by-login';

import type { LinkedSessionTarget } from '../equipment/session-navigation';
export type { LinkedSessionTarget };
export function useOpenLinkedSession(
  s: ReturnType<typeof usePPPoEState>,
  target: LinkedSessionTarget | undefined,
  onOpen: (row: PPRow, refreshed: boolean) => void,
) {
  const consumed = useRef('');
  async function open(accept: () => boolean) {
    const observation = s.current?.observation_id;
    if (!target || !observation || target.deviceID !== s.device.id) return;
    const refreshed = observation !== target.observation || !target.row;
    if (refreshed && !target.login) return;
    if (!refreshed) s.setDetailTab('information');
    return s.runDetail(
      (accept) =>
        refreshed
          ? refreshLinkedSession(s, target, observation, accept)
          : pppoeAPI.detail(
              s.profile,
              s.activation,
              target.deviceID,
              observation,
              target.row,
            ),
      (r) => {
        const row = r.data?.rows?.[0];
        if (row) onOpen(row, refreshed);
        else s.setError('O login solicitado não apareceu na leitura atual.');
      },
      accept,
    );
  }
  const { context, current, loading } = s;
  const key = target
    ? [
        context,
        target.deviceID,
        target.observation,
        target.row,
        target.login,
        current?.observation_id,
      ].join('|')
    : '';
  useEffect(() => {
    if (!key) consumed.current = '';
  }, [key]);
  return useScreenRead({
    doc: s.doc,
    enabled: Boolean(key && current && !loading),
    scope: key,
    cadence: 0,
    retryAfterTimeout: true,
    read: async (accept) => {
      if (consumed.current === key) return;
      if ((await open(accept)) === 'retry') return 'retry';
      if (accept()) consumed.current = key;
    },
  });
}

async function refreshLinkedSession(
  s: ReturnType<typeof usePPPoEState>,
  target: LinkedSessionTarget,
  observation: string,
  accept: () => boolean,
): Promise<PPResult> {
  const rows = await sessionsForLogin(
    {
      profile: s.profile,
      activation: s.activation,
      concentrator: target.deviceID,
      login: target.login || '',
    },
    observation,
    accept,
  );
  return {
    code: 'OK',
    profile_id: s.profile,
    activation_id: s.activation,
    data: { rows, total: rows.length },
  };
}
