import type { PPRate, PPReadResult } from '../../platform/wails/pppoe-types';

export type RateCache = Record<string, { download?: PPRate; upload?: PPRate }>;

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
