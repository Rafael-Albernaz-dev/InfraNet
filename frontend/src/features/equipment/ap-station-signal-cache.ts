import type { APStationSignal } from '../../platform/wails/pppoe-types';

export const stationSignalLifetime = 30_000;

export type RetainedStationSignal = {
  signal: APStationSignal;
  expires: number;
};

export function retainStationSignal(
  previous: RetainedStationSignal | undefined,
  result: APStationSignal | undefined,
  now: number,
) {
  if (result?.at) {
    const expires = Date.parse(result.at) + stationSignalLifetime;
    if (expires > now) return { signal: result, expires };
  }
  const code = result?.code || 'AP_REGISTRATION_UNREACHABLE';
  if (
    previous?.signal.at &&
    previous.expires > now &&
    [
      'AP_REGISTRATION_UNREACHABLE',
      'AP_REGISTRATION_TIMEOUT',
      'AP_REGISTRATION_FAILED',
    ].includes(code)
  )
    return { ...previous, signal: { ...previous.signal, code } };
  return {
    signal: { seen: false, code },
    expires: now + stationSignalLifetime,
  };
}
