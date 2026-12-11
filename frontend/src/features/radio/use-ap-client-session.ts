import { useState } from 'react';
import { useScreenRead } from '../../shared/hooks/use-screen-read';
import { isTransientRead } from '../../shared/read-retry';
import { pppoeAPI, type PPRow } from '../../platform/wails/presentation';
import type { RadioClient } from '../equipment/radio-api';
import type { ClientContext } from './radio-ap-client';

export function useAPClientSession(
  state: ClientContext,
  session: RadioClient['session'],
  doc?: Document,
) {
  const [data, setData] = useState<{ key: string; row?: PPRow; at?: string }>();
  const { profile, activation } = state;
  const key = JSON.stringify([
    profile,
    activation,
    session?.concentrator_id,
    session?.observation_id,
    session?.row_id,
  ]);
  useScreenRead({
    doc,
    enabled: Boolean(session),
    scope: key,
    cadence: 5000,
    read: async (current) => {
      if (!session) return;
      const source = [profile, activation, session.concentrator_id] as const;
      const [r, observation] = await Promise.all([
        pppoeAPI.detail(...source, session.observation_id, session.row_id),
        pppoeAPI.current(...source),
      ]);
      if (!current()) return;
      if (isTransientRead(r.code)) return 'retry';
      if (
        r.code !== 'OK' ||
        r.profile_id !== profile ||
        r.activation_id !== activation
      )
        return;
      const observed = observation.data?.current;
      setData({
        key,
        row: r.data?.rows?.find((item) => item.row_id === session.row_id),
        at:
          observed?.observation_id === session.observation_id
            ? observed?.provenance?.ended_at
            : undefined,
      });
    },
  });
  return data?.key === key && data.row?.row_id === session?.row_id
    ? data
    : undefined;
}
