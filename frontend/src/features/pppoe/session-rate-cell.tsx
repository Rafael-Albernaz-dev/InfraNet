import { useContext, useSyncExternalStore } from 'react';
import type { PPRow } from '../../platform/wails/pppoe-types';
import { formatInstantRate } from './live-rate-cache';
import { SessionRates } from './session-rate-store';

export function SessionRate({
  device,
  row,
  direction,
}: {
  device: string;
  row: PPRow;
  direction: 'download' | 'upload';
}) {
  const store = useContext(SessionRates);
  const value = useSyncExternalStore(
    (read) => store?.subscribe(device, row.row_id, read) ?? (() => {}),
    () => store?.get(device, row.row_id)?.[direction],
  );
  return row.state === 'OFFLINE'
    ? '—'
    : formatInstantRate(value ?? row[direction]);
}
