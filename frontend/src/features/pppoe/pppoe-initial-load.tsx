import { useRef } from 'react';
import { useScreenRead } from '../../shared/hooks/use-screen-read';
import { isTransientRead } from '../../shared/read-retry';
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
export function usePPPoEInitialLoad(
  p: SharedCtx,
  initialCurrent: Promise<PPResult | undefined> | undefined,
  listVisible: boolean,
) {
  const usedCurrent = useRef<typeof initialCurrent>(undefined);
  const { context, refresh, profile, activation, device, valid, lifeRef } = p;
  return useScreenRead({
    doc: p.doc,
    enabled: Boolean(profile && activation && device.id),
    scope: JSON.stringify([context, refresh]),
    cadence: listVisible ? 5000 : 2000,
    onTimeout: () => p.setInitialFailed(true),
    read: async (current) => {
      const generation = lifeRef.current.generation;
      const owns = () => current() && generation === lifeRef.current.generation;
      try {
        const pending =
          usedCurrent.current !== initialCurrent ? initialCurrent : undefined;
        usedCurrent.current = initialCurrent;
        const first = await pending;
        if (!owns()) return;
        const r =
          first?.code === 'OK' && valid(generation, first)
            ? first
            : await api.current(profile, activation, device.id);
        if (!owns()) return;
        if (isTransientRead(r.code)) return 'retry';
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
        if (p.initialFailed) p.setError('');
        p.setInitialFailed(false);
        p.setLoading(false);
        await loadBlockedCount(p, owns, listVisible);
      } catch {
        if (current()) {
          p.setError('Serviço indisponível. Tente abrir novamente.');
          p.setInitialFailed(true);
          p.setLoading(false);
        }
      }
    },
  });
}

async function loadBlockedCount(
  p: SharedCtx,
  owns: () => boolean,
  listVisible: boolean,
) {
  if (!listVisible) return;
  try {
    const r = await pppCatalogAPI.summary(p.profile, p.activation, p.device.id);
    if (owns() && r.code === 'OK') p.setBlockedCount(r.data?.summary?.blocked);
  } catch {
    // The counter will be retried on the next scheduled read.
  }
}
