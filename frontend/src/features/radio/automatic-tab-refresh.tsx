import { useEffect, useEffectEvent, type RefObject } from 'react';
import type { RefreshOpeningRef } from '../equipment/use-refresh-on-open';
import type { RadioEquipmentState } from './radio-equipment-state';
import { useRefreshOnOpen } from '../equipment/use-refresh-on-open';
import { useRefreshAttempt } from '../equipment/use-refresh-attempt';
import { isWebRadioReading } from './radio-reading-source';

export const AP_REGISTRATION_INTERVAL_SECONDS = 2;

export function useRadioTabRefresh(
  state: RadioEquipmentState,
  tab: string,
  available: boolean,
  refresh: () => void,
  decision?: RefreshOpeningRef,
) {
  const scope = `${state.profile}|${state.activation}`;
  const history = useRefreshAttempt(
    scope,
    state.currentDevice,
    state.radio.view?.job,
  );
  useRefreshOnOpen({
    decision,
    opening: tab === 'Resumo' ? `${state.device.id}|Resumo` : '',
    scope,
    ready: !state.loading && history.ready,
    input: {
      observedAt: state.reading?.observed_at,
      device: { ...state.currentDevice, last_attempt: history.attempt },
      vaultAvailable: available,
      serviceAvailable: available,
      reading: state.radio.busy,
    },
    refresh,
  });
  useWebRadioRefresh(
    tab === 'Resumo' &&
      available &&
      !state.blocked &&
      !state.radio.busy &&
      !state.radio.error &&
      isWebRadioReading(state.reading),
    refresh,
  );
}

export function useAPRegistrationRefresh(
  state: RadioEquipmentState,
  enabled: boolean,
  root: RefObject<HTMLElement | null>,
  refresh: () => void,
) {
  const attempt = useEffectEvent(() => {
    const panel = root.current;
    if (
      !panel ||
      panel.closest('[hidden]') ||
      panel.ownerDocument.visibilityState === 'hidden'
    )
      return;
    if (
      state.blocked ||
      state.loading ||
      state.radio.busy ||
      state.radio.error ||
      state.credentialRefused ||
      state.reading?.perspective === 'CPE'
    )
      return;
    if (state.currentDevice.fingerprint) refresh();
  });
  useEffect(() => {
    if (!enabled) return;
    const timer = setInterval(
      () => attempt(),
      AP_REGISTRATION_INTERVAL_SECONDS * 1000,
    );
    return () => clearInterval(timer);
  }, [enabled, state.device.id, state.profile, state.activation]);
}

function useWebRadioRefresh(enabled: boolean, refresh: () => void) {
  const attempt = useEffectEvent(refresh);
  useEffect(() => {
    if (!enabled) return;
    const timer = setTimeout(() => attempt(), 60_000);
    return () => clearTimeout(timer);
  }, [enabled]);
}
