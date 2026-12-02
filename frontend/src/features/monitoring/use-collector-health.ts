import { useState } from 'react';
import {
  SCREEN_READ_DEADLINE_MS,
  useScreenRead,
  type ScreenReadStatus,
} from '../../shared/hooks/use-screen-read';
import {
  collectorAPI,
  type CollectorReadHealth,
  type CollectorReadHealthResult,
} from '../../platform/wails/collector';
import { shareInFlight } from '../../shared/in-flight';

export const COLLECTOR_HEALTH_POLL_MS = 10_000;

const shareHealthRead = shareInFlight<CollectorReadHealthResult>(
  SCREEN_READ_DEADLINE_MS,
);

export type CollectorHealthLoad = {
  health: CollectorReadHealth | null;
  loading: boolean;
  error: string;
  retry: () => void;
  readStatus: ScreenReadStatus;
};

export function useCollectorHealth(
  enabled: boolean,
  container: HTMLElement | null,
  initial?: CollectorReadHealth,
): CollectorHealthLoad {
  const [health, setHealth] = useState<CollectorReadHealth | null>(
    initial ?? null,
  );
  const [loading, setLoading] = useState(!initial && enabled);
  const [error, setError] = useState('');
  const readStatus = useScreenRead({
    doc: container?.ownerDocument,
    enabled: enabled && !initial,
    scope: 'collector-health',
    cadence: COLLECTOR_HEALTH_POLL_MS,
    read: async (current) => {
      try {
        const res = await shareHealthRead('collector-health', () =>
          collectorAPI.health(),
        );
        if (!current()) return;
        if (res.code === 'OK' && res.health) {
          setHealth(res.health);
          setError('');
        } else {
          setError(res.code || 'SERVICE_UNAVAILABLE');
        }
      } catch {
        if (current()) setError('SERVICE_UNAVAILABLE');
      } finally {
        if (current()) setLoading(false);
      }
    },
  });

  return {
    health: initial ?? health,
    loading: initial ? false : loading,
    error: initial ? '' : error,
    retry: readStatus.retry,
    readStatus,
  };
}
