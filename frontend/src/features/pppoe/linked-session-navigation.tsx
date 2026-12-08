import type { PPRow } from '../../platform/wails/presentation';
import {
  useScreenActive,
  useScreenPreload,
} from '../../shared/screen-visibility';
import { useEffect, useEffectEvent, useRef } from 'react';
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
  const active = useScreenActive();
  const preload = useScreenPreload();
  const consumed = useRef('');
  const open = useEffectEvent(() => {
    const observation = s.current?.observation_id;
    if (!target || !observation || target.deviceID !== s.device.id) return;
    const refreshed = observation !== target.observation || !target.row;
    if (refreshed && !target.login) return;
    if (!refreshed) s.setDetailTab('information');
    void s.runDetail(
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
    );
  });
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
    if (
      (!active && !preload) ||
      !key ||
      !current ||
      loading ||
      consumed.current === key
    )
      return;
    consumed.current = key;
    open();
  }, [active, preload, key, current, loading]);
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
