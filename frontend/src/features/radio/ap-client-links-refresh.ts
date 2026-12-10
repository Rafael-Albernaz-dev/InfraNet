import { useEffect } from 'react';
import type { RefObject } from 'react';
import { radioAPI, type RadioReading } from '../equipment/radio-api';
import type { RadioEquipmentState } from './radio-equipment-state';
import { useLatestRef } from '../../shared/hooks/use-latest-ref';

function foregroundRead({ radio }: RadioEquipmentState) {
  return radio.busy && !radio.background;
}

function registrationTime(reading?: RadioReading) {
  return (
    Date.parse(reading?.registration_at || reading?.observed_at || '') || 0
  );
}

function ownsAPPage(
  current: RadioEquipmentState,
  offset: number,
  owner: number,
) {
  if (foregroundRead(current) || current.offset !== offset) return false;
  return current.radio.background || current.radio.owner() === owner;
}

// Refresh the local projection while background enrollment completes; this
// never starts an SSH read and never replaces a foreground operation's result.
export function useAPClientLinksRefresh(
  state: RadioEquipmentState,
  enabled: boolean,
  root: RefObject<HTMLElement | null>,
) {
  const latest = useLatestRef(state);
  const { profile, activation, device } = state;
  useEffect(() => {
    if (!enabled) return;
    let alive = true;
    let pending = false;
    const read = async () => {
      const current = latest.current;
      if (
        pending ||
        foregroundRead(current) ||
        root.current?.ownerDocument.visibilityState === 'hidden'
      )
        return;
      pending = true;
      const owner = current.radio.owner();
      const offset = current.offset;
      try {
        const r = await radioAPI.current(
          profile,
          activation,
          device.id,
          '',
          offset,
        );
        if (!alive || !ownsAPPage(latest.current, offset, owner)) return;
        if (
          r.code !== 'OK' ||
          r.profile_id !== profile ||
          r.activation_id !== activation ||
          !r.data
        )
          return;
        const incoming = r.data;
        latest.current.radio.setView((old) => {
          if (!old) return incoming;
          const currentReading =
            registrationTime(old.reading) > registrationTime(incoming.reading);
          return {
            ...old,
            reading: currentReading ? old.reading : incoming.reading,
            ap_code: incoming.ap_code,
            ap_map_divergence: incoming.ap_map_divergence,
          };
        });
      } catch {
        // The last reading stays visible; the existing explicit refresh reports failures.
      } finally {
        pending = false;
      }
    };
    const timer = setInterval(() => void read(), 2000);
    return () => {
      alive = false;
      clearInterval(timer);
    };
  }, [profile, activation, device.id, enabled, latest, root]);
}
