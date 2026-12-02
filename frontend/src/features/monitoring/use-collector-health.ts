import { useCallback, useEffect, useRef, useState } from 'react';
import {
  collectorAPI,
  type CollectorReadHealth,
  type CollectorReadHealthResult,
} from '../../platform/wails/collector';
import { shareInFlight } from '../../shared/in-flight';

export const COLLECTOR_HEALTH_POLL_MS = 10_000;

const shareHealthRead = shareInFlight<CollectorReadHealthResult>();

export type CollectorHealthLoad = {
  health: CollectorReadHealth | null;
  loading: boolean;
  error: string;
  retry: () => void;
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
  const [tick, setTick] = useState(0);
  const inFlightRef = useRef(false);

  const retry = useCallback(() => setTick((n) => n + 1), []);

  useEffect(() => {
    if (initial || !enabled) return;
    let alive = true;
    const doc = container?.ownerDocument;
    const load = async () => {
      if (inFlightRef.current) return;
      if (doc?.visibilityState === 'hidden') return;
      inFlightRef.current = true;
      try {
        const res = await shareHealthRead('collector-health', () =>
          collectorAPI.health(),
        );
        if (!alive) return;
        if (res.code === 'OK' && res.health) {
          setHealth(res.health);
          setError('');
        } else {
          setError(res.code || 'SERVICE_UNAVAILABLE');
        }
      } catch {
        if (alive) setError('SERVICE_UNAVAILABLE');
      } finally {
        inFlightRef.current = false;
        if (alive) setLoading(false);
      }
    };
    const onVisibility = () => {
      if (doc?.visibilityState !== 'hidden') void load();
    };
    void load();
    const timer = setInterval(() => void load(), COLLECTOR_HEALTH_POLL_MS);
    doc?.addEventListener('visibilitychange', onVisibility);
    return () => {
      alive = false;
      inFlightRef.current = false;
      clearInterval(timer);
      doc?.removeEventListener('visibilitychange', onVisibility);
    };
  }, [enabled, container, initial, tick]);

  return {
    health: initial ?? health,
    loading: initial ? false : loading,
    error: initial ? '' : error,
    retry,
  };
}
