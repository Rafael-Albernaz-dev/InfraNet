import {
  eventsAPI,
  pppoeAPI,
  type EventRow,
  type PPSessionHistory,
} from '../../platform/wails/presentation';
import type { HistoryProps } from './session-history-state';
import { readSessionLog } from './session-log-read';
import { sessionTimeline, transferKind } from './session-timeline';

export type Days = 7 | 30 | 90;

async function connections(
  p: HistoryProps,
  days: Days,
  current: () => boolean,
) {
  const rows: PPSessionHistory[] = [];
  const seen = new Set<string>();
  let cursor = '';
  while (current()) {
    if (seen.has(cursor)) throw Error('Cursor repetido');
    seen.add(cursor);
    const r = await pppoeAPI.history(
      p.profile,
      p.activation,
      p.device.id,
      p.login,
      '',
      days,
      cursor,
    );
    if (
      r.code !== 'OK' ||
      r.profile_id !== p.profile ||
      r.activation_id !== p.activation ||
      !r.data
    )
      throw Error('Conexões');
    rows.push(...(r.data.history || []));
    cursor = r.data.next_cursor || '';
    if (!cursor) break;
  }
  return rows;
}

async function events(
  p: HistoryProps,
  days: Days,
  current: () => boolean,
  query: { kind: string } | { subject: string; device_id: string },
) {
  const rows: EventRow[] = [];
  while (current()) {
    const r = await eventsAPI.list(p.profile, p.activation, {
      ...query,
      period: ({ 7: '7d', 30: '30d', 90: '1y' } as const)[days],
      offset: rows.length,
      limit: 500,
    });
    if (
      r.code !== 'OK' ||
      r.profile_id !== p.profile ||
      r.activation_id !== p.activation ||
      !r.data
    )
      throw Error('Eventos');
    rows.push(...r.data.rows);
    if (!r.data.more || !r.data.rows.length) break;
  }
  const cutoff = Date.now() - 90 * 86400000;
  return days === 90
    ? rows.filter((row) => Date.parse(row.started_at) >= cutoff)
    : rows;
}

export async function readTimeline(
  p: HistoryProps,
  days: Days,
  current: () => boolean,
) {
  const [sessions, log, local, transfers] = await Promise.allSettled([
    connections(p, days, current),
    readSessionLog(p, `${days}d`, current),
    events(p, days, current, { device_id: p.device.id, subject: p.login }),
    // Transfer events belong to the CPE and may have a different subject.
    events(p, days, current, { kind: transferKind }),
  ]);
  const failures: string[] = [];
  if (sessions.status === 'rejected') failures.push('conexões');
  if (log.status === 'rejected' || !log.value || log.value.error)
    failures.push('log PPP');
  if (local.status === 'rejected' || transfers.status === 'rejected')
    failures.push('eventos');
  const rows = sessionTimeline(
    p.login,
    sessions.status === 'fulfilled' ? sessions.value : [],
    log.status === 'fulfilled' ? log.value?.rows || [] : [],
    [
      ...(local.status === 'fulfilled'
        ? local.value.filter((e) => e.kind !== transferKind)
        : []),
      ...(transfers.status === 'fulfilled'
        ? transfers.value.filter((e) => e.kind === transferKind)
        : []),
    ],
  );
  return { rows, failures, at: new Date().toISOString() };
}
