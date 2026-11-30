import type { PPInterval } from '../../platform/wails/pppoe-types';
import { routerDurationSeconds } from '../../shared/format/network-format-number';
import { formatDuration } from './network-format';

export function formatPPUptime(value?: PPInterval | string): string {
  if (typeof value === 'string') {
    const seconds = routerDurationSeconds(value);
    return seconds !== undefined && Number.isFinite(seconds)
      ? formatDuration(seconds)
      : 'Não informado nesta leitura';
  }
  return value && value.known && value.max >= value.min
    ? formatDuration(value.min / 1e9)
    : 'Não informado nesta leitura';
}
