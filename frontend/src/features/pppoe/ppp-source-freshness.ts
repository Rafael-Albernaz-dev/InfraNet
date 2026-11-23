import { formatClock, readingAge } from '../equipment/equipment-reading-format';
import type { PPPEntry } from '../../platform/wails/ppp-catalog';
import type { PPPSource } from '../../platform/wails/pppoe-types';
import type { PPPTableInput } from './use-ppp-table';

export type PPPSessionFreshness = {
  anyFresh: boolean;
  noneFresh: boolean;
  stale: PPPSource[];
  latestClock: string;
};

function latestSourceClock(sources: PPPSource[]): string {
  let latest = -Infinity;
  let latestAt = '';
  for (const source of sources) {
    if (!source.read_at) continue;
    const ms = Date.parse(source.read_at);
    if (Number.isFinite(ms) && ms > latest) {
      latest = ms;
      latestAt = source.read_at;
    }
  }
  return formatClock(latestAt);
}

export function pppSessionFreshness(
  screen: PPPTableInput['screen'],
  sources: PPPSource[] | undefined,
  counts: Record<string, number> | undefined,
): PPPSessionFreshness {
  if (screen !== 'sessions') {
    return { anyFresh: false, noneFresh: false, stale: [], latestClock: '' };
  }
  if (!sources || sources.length === 0) {
    return {
      anyFresh: Boolean(counts),
      noneFresh: false,
      stale: [],
      latestClock: '',
    };
  }
  const anyFresh = sources.some((s) => s.fresh);
  return {
    anyFresh,
    noneFresh: !anyFresh,
    stale: sources.filter((s) => !s.fresh),
    latestClock: latestSourceClock(sources),
  };
}

export function pppBlockAge(
  freshness: PPPSessionFreshness,
  dates: string[],
): string {
  if (!freshness.noneFresh) return readingAge(dates[0]);
  return freshness.latestClock ? `última leitura ${freshness.latestClock}` : '';
}

export function pppReadingDates(
  screen: PPPTableInput['screen'],
  entries: PPPEntry[],
  catalog: Record<string, string> | undefined,
) {
  if (screen === 'sessions')
    return entries.flatMap((e) => (e.at ? [e.at] : [])).sort();
  return Object.values(catalog || {}).sort();
}
