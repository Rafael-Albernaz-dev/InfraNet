import {
  useEffect,
  useEffectEvent,
  useLayoutEffect,
  type RefObject,
} from 'react';
import { radioServiceFailure } from './radio-equipment-status';
import type { RefreshOpeningRef } from '../equipment/use-refresh-on-open';
import type { RadioEquipmentState } from './radio-equipment-state';
import { useRefreshOnOpen } from '../equipment/use-refresh-on-open';
import { useRefreshAttempt } from '../equipment/use-refresh-attempt';
import type { RadioReading } from '../equipment/radio-api';
import {
  RadioCodes,
  RadioFamilies,
  RadioModes,
  RadioRoles,
} from '../equipment/radio-contract';

export const AP_REGISTRATION_INTERVAL_SECONDS = 2;

export function useRadioHeaderReading(
  reading: RadioReading | undefined,
  publish?: (reading: RadioReading | undefined) => void,
) {
  useLayoutEffect(() => publish?.(reading), [publish, reading]);
}

function radioSheetVisible(panel: HTMLElement | null) {
  return Boolean(
    panel &&
    !panel.closest('[hidden]') &&
    panel.ownerDocument.visibilityState !== 'hidden',
  );
}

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
}

export function useAPRegistrationRefresh(
  state: RadioEquipmentState,
  enabled: boolean,
  root: RefObject<HTMLElement | null>,
  refresh: () => void,
) {
  const attempt = useEffectEvent(() => {
    if (!radioSheetVisible(root.current)) return;
    if (
      state.blocked ||
      state.loading ||
      state.radio.busy ||
      (state.radio.error && !retryableRegistration(state)) ||
      state.credentialRefused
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

function retryableRegistration(state: RadioEquipmentState) {
  if (radioServiceFailure(state)) return true;
  const code = state.radio.view?.job?.code;
  return (
    state.radio.background &&
    (code === RadioCodes.AP_REGISTRATION_TIMEOUT ||
      code === RadioCodes.AP_REGISTRATION_UNREACHABLE ||
      code === RadioCodes.RADIO_WINDOW_ENDED)
  );
}

export function useCPEReadingRefresh(
  state: RadioEquipmentState,
  available: boolean,
  tab: string | undefined,
  root: RefObject<HTMLElement | null>,
) {
  const enabled =
    available &&
    state.device.role === RadioRoles.cpe &&
    (tab === 'Resumo' || tab === 'Enlace');
  const attempt = useEffectEvent(() => {
    if (!radioSheetVisible(root.current)) return;
    const { radio, currentDevice } = state;
    if (
      state.blocked ||
      state.loading ||
      radio.busy ||
      (radio.error && !retryableCPERefresh(state)) ||
      state.credentialRefused
    )
      return;
    const previous = currentDevice.last_attempt;
    if (
      previous?.device_revision === currentDevice.revision &&
      (previous.code === RadioCodes.REMOTE_AUTH_FAILED ||
        previous.code === RadioCodes.TRUST_CHANGED)
    )
      return;
    if (currentDevice.role === RadioRoles.cpe && currentDevice.fingerprint)
      void radio.start(
        RadioModes.cpeRefresh,
        RadioFamilies.standalone,
        'background',
      );
  });
  useEffect(() => {
    if (!enabled) return;
    const timer = setInterval(() => attempt(), 2000);
    return () => clearInterval(timer);
  }, [enabled, state.device.id, state.profile, state.activation]);
}

function retryableCPERefresh(state: RadioEquipmentState) {
  if (radioServiceFailure(state)) return true;
  const { radio } = state;
  const code = radio.view?.ap_code || radio.view?.job?.code;
  return (
    radio.background &&
    [
      'DEADLINE_EXCEEDED',
      'CONNECT_FAILED',
      RadioCodes.SSH_CONNECTION_LOST,
      RadioCodes.RADIO_WINDOW_ENDED,
    ].includes(code || '')
  );
}
