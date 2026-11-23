import { useEffect, useState } from 'react';
import { pppoeAPI, type PPRow } from '../../platform/wails/presentation';
import type { RadioClient } from '../equipment/radio-api';
import type { ClientContext } from './radio-ap-client';

export function useAPClientSession(
  state: ClientContext,
  session: RadioClient['session'],
) {
  const [data, setData] = useState<{ row?: PPRow; at?: string }>();
  const { profile, activation } = state;
  useEffect(() => {
    if (!session) return;
    let alive = true;
    const source = [profile, activation, session.concentrator_id] as const;
    void Promise.all([
      pppoeAPI.detail(...source, session.observation_id, session.row_id),
      pppoeAPI.current(...source),
    ])
      .then(([r, observation]) => {
        if (
          !alive ||
          r.code !== 'OK' ||
          r.profile_id !== profile ||
          r.activation_id !== activation
        )
          return;
        const current = observation.data?.current;
        setData({
          row: r.data?.rows?.find((item) => item.row_id === session.row_id),
          at:
            current?.observation_id === session.observation_id
              ? current?.provenance?.ended_at
              : undefined,
        });
      })
      .catch(() => {});
    return () => {
      alive = false;
    };
  }, [profile, activation, session]);
  return data?.row?.row_id === session?.row_id ? data : undefined;
}
