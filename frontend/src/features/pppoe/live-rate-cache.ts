import { formatRate } from '../equipment/network-format';
import type { PPRate } from '../../platform/wails/pppoe-types';

export function formatInstantRate(rate?: PPRate | null): string {
  if (
    !rate ||
    !Number.isFinite(rate.min) ||
    !Number.isFinite(rate.max) ||
    rate.min < 0 ||
    rate.max < rate.min
  ) {
    return formatRate(undefined);
  }
  return formatRate((rate.min + rate.max) / 2);
}
