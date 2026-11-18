import { formatRate } from '../equipment/network-format';
import type { PPRate, PPReadResult } from '../../platform/wails/pppoe-types';

export type RateCache = Record<string, { download?: PPRate; upload?: PPRate }>;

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

export function mergeLiveRates(
  old: RateCache,
  rows: PPReadResult['rows'],
): RateCache {
  const next = { ...old };
  for (const r of rows) {
    if (r.row_id && (r.download || r.upload)) {
      next[r.row_id] = { download: r.download, upload: r.upload };
    }
  }
  const keys = Object.keys(next);
  if (keys.length > 2000) {
    for (const k of keys.slice(0, keys.length - 2000)) delete next[k];
  }
  return next;
}
