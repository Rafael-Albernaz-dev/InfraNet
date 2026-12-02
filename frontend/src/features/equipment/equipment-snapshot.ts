import { useEffect, useState } from 'react';
import { useScreenActive } from '../../shared/screen-visibility';
import { deviceMonitoringAPI } from '../../platform/wails/presentation';
import type { PPReadRow } from '../../platform/wails/presentation';

export function useDisplayNow(interval = 30000) {
  const active = useScreenActive();
  const [now, setNow] = useState(Date.now);
  useEffect(() => {
    if (!active || interval === 0) return;
    const timer = setInterval(() => setNow(Date.now()), interval);
    return () => clearInterval(timer);
  }, [active, interval]);
  return now;
}

// Only an authorized local projection. This hook never starts a remote reading.
export function useEquipmentSnapshot(
  profile: string,
  activation: string,
  device: string,
  revision: number,
  refresh: string | number = 0,
) {
  const key = [profile, activation, device, revision, refresh].join('|');
  const [state, setState] = useState<{
    key: string;
    rows: PPReadRow[];
    failed: boolean;
  }>();
  useEffect(() => {
    let alive = true;
    void Promise.resolve()
      .then(async () => {
        const rows: PPReadRow[] = [];
        let cursor = '',
          pages = 0;
        do {
          const r = await deviceMonitoringAPI.current(
            profile,
            activation,
            device,
            'equipment',
            cursor,
          );
          if (!alive) return;
          if (
            r.profile_id !== profile ||
            r.activation_id !== activation ||
            r.code !== 'OK'
          )
            throw new Error('snapshot unavailable');
          rows.push(...(r.data?.read?.rows || []));
          cursor = r.data?.next_cursor || '';
          pages++;
        } while (cursor && pages < 9);
        if (cursor) throw new Error('snapshot over physical port limit');
        setState({ key, rows, failed: false });
      })
      .catch(() => {
        if (alive) setState({ key, rows: [], failed: true });
      });
    return () => {
      alive = false;
    };
  }, [profile, activation, device, revision, refresh, key]);
  return state?.key === key ? state : undefined;
}
