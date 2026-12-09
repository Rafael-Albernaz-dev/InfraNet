import { useCallback, useEffect, useState } from 'react';
import {
  collectorAPI,
  type NetworkServiceStatus,
} from '../../platform/wails/collector';

const POLL_INTERVAL_MS = 2_000;
const TICK_INTERVAL_MS = 1_000;

export function useNetworkService(
  enabled: boolean,
  container: HTMLElement | null,
  initial?: NetworkServiceStatus,
  fixedNowMs?: number,
) {
  const [fetched, setFetched] = useState<NetworkServiceStatus | null>(null);
  const [loading, setLoading] = useState(!initial && enabled);
  const [error, setError] = useState('');
  const [errorSince, setErrorSince] = useState<number | null>(null);
  const [lastSuccessAt, setLastSuccessAt] = useState(0);
  const [tickNowMs, setTickNowMs] = useState(() => fixedNowMs ?? Date.now());

  const refresh = useCallback(async () => {
    if (!enabled || initial) return;
    try {
      const res = await collectorAPI.networkServiceStatus();
      if (res.code === 'OK' && res.status) {
        setFetched(res.status);
        setError('');
        setErrorSince(null);
        setLastSuccessAt(Date.now());
      } else {
        setError(res.code || 'SERVICE_UNAVAILABLE');
        setErrorSince((prev) => prev ?? Date.now());
      }
    } catch {
      setError('SERVICE_UNAVAILABLE');
      setErrorSince((prev) => prev ?? Date.now());
    } finally {
      setLoading(false);
    }
  }, [enabled, initial]);

  useEffect(() => {
    if (initial !== undefined || !enabled) return;
    const doc = container?.ownerDocument;
    if (!doc) return;
    let active = true;
    let pending = false;
    const poll = async () => {
      if (!active || pending || doc.visibilityState === 'hidden') return;
      pending = true;
      try {
        await refresh();
      } finally {
        pending = false;
      }
    };
    const init = setTimeout(poll, 0);
    const timer = setInterval(poll, POLL_INTERVAL_MS);
    const onVisible = () => {
      if (doc.visibilityState !== 'hidden') poll();
    };
    doc.addEventListener('visibilitychange', onVisible);
    return () => {
      active = false;
      clearTimeout(init);
      clearInterval(timer);
      doc.removeEventListener('visibilitychange', onVisible);
    };
  }, [enabled, initial, container, refresh]);

  useEffect(() => {
    if (fixedNowMs !== undefined || !enabled) return;
    const id = setInterval(() => setTickNowMs(Date.now()), TICK_INTERVAL_MS);
    return () => clearInterval(id);
  }, [enabled, fixedNowMs]);

  const status = initial ?? (enabled ? fetched : null);
  const nowMs = fixedNowMs ?? tickNowMs;
  const activeError = initial !== undefined || !enabled ? '' : error;

  return {
    status,
    loading: initial !== undefined || !enabled ? false : loading,
    error: activeError,
    errorSince: activeError ? errorSince : null,
    lastSuccessAt,
    nowMs,
    refresh,
    setStatus: setFetched,
  };
}
