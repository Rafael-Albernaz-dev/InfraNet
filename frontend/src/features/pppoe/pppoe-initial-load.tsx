import { useLatestRef } from '../../shared/hooks/use-latest-ref';
import { useEffect } from 'react';
import { equipmentMessage } from '../equipment/equipment-api';
import { pppoeErrorMessage } from './pppoe-context-actions';
import type { SharedCtx } from './pppoe-state';
import type { PPResult } from '../../platform/wails/presentation';
import {
  pppCatalogAPI,
  pppoeAPI as api,
} from '../../platform/wails/presentation';
function formatAttemptStatus(r: PPResult): string {
  const a = r.data?.attempt;
  if (
    !a ||
    (a.quality?.status === 'complete' &&
      a.state !== 'FAILED' &&
      a.state !== 'CANCELLED')
  ) {
    return '';
  }
  const kind = a.quality?.status === 'limited' ? 'limitada' : 'incompleta';
  const eligible = a.quality?.counts_known
    ? `${a.quality.eligible} elegíveis; `
    : '';
  const suffix = r.data?.current
    ? 'A tabela continua sendo a última leitura boa, na data indicada.'
    : 'Nenhuma leitura boa disponível.';
  return `Tentativa ${kind}: ${eligible}${equipmentMessage(a.code || 'SERVICE_UNAVAILABLE')} ${suffix}`;
}
export function usePPPoEInitialLoad(p: SharedCtx) {
  const { context, refresh, profile, activation, device, valid, lifeRef } = p;
  const latestRef = useLatestRef(p);
  useEffect(() => {
    const p = latestRef.current;

    const generation = lifeRef.current.generation;
    let stopped = false;
    void (async () => {
      p.setLoading(true);
      p.setInitialFailed(false);
      const r = await api.current(profile, activation, device.id);
      if (stopped || generation !== lifeRef.current.generation) return;
      if (!valid(generation, r) || r.code !== 'OK' || !r.data) {
        p.setError(
          r.code === 'OK'
            ? 'Leitura de sessões indisponível.'
            : pppoeErrorMessage(r),
        );
        p.setInitialFailed(true);
        p.setLoading(false);
        return;
      }
      p.setCurrent((old) =>
        !r.data?.current ||
        old?.observation_id === r.data.current.observation_id
          ? old
          : r.data.current,
      );
      p.setLastAttempt(r.data.attempt);
      p.setAttempt(formatAttemptStatus(r));
      p.setLoading(false);
      const sum = await Promise.resolve()
        .then(() => pppCatalogAPI.summary(profile, activation, device.id))
        .catch(() => undefined);
      if (!stopped && sum?.code === 'OK')
        p.setBlockedCount(sum.data?.summary?.blocked);
    })().catch(() => {
      if (!stopped) {
        p.setError('Serviço indisponível. Tente abrir novamente.');
        p.setInitialFailed(true);
        p.setLoading(false);
      }
    });
    return () => {
      stopped = true;
    };
  }, [
    latestRef,
    context,
    refresh,
    profile,
    activation,
    device.id,
    valid,
    lifeRef,
  ]);
}
