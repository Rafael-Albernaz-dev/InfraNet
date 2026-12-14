import {
  eventsAPI,
  type EventRow,
  type EventsQueryInput,
  type EventsResult,
} from '../../platform/wails/events';

function sameActivation(
  result: EventsResult,
  profile: string,
  activation: string,
) {
  if (result.code !== 'OK') return result;
  if (
    result.data &&
    result.profile_id === profile &&
    result.activation_id === activation
  )
    return result;
  return {
    code: 'SERVICE_UNAVAILABLE',
    profile_id: profile,
    activation_id: activation,
  };
}

async function readPrefix(
  profile: string,
  activation: string,
  query: EventsQueryInput,
  end: number,
  current: () => boolean,
) {
  const rows: EventRow[] = [];
  let first: NonNullable<EventsResult['data']> | undefined;
  while (rows.length < end && current()) {
    const result = sameActivation(
      await eventsAPI.list(profile, activation, {
        ...query,
        offset: rows.length,
        limit: Math.min(end - rows.length, 500),
      }),
      profile,
      activation,
    );
    const data = result.data;
    if (result.code !== 'OK' || !data) return result;
    first ??= data;
    rows.push(...data.rows);
    if (!data.rows.length || rows.length >= data.total) break;
  }
  return {
    code: 'OK',
    profile_id: profile,
    activation_id: activation,
    data: first && { ...first, rows },
  };
}

function rowID(row: EventRow) {
  return (
    row.event_id ||
    JSON.stringify([row.device_id, row.kind, row.subject, row.started_at])
  );
}

function compareEvents(a: EventRow, b: EventRow) {
  return (
    (b.ended_at || b.started_at).localeCompare(a.ended_at || a.started_at) ||
    b.started_at.localeCompare(a.started_at) ||
    rowID(b).localeCompare(rowID(a))
  );
}

export async function readCriticalOrOpen(
  profile: string,
  activation: string,
  query: EventsQueryInput,
  current: () => boolean,
): Promise<EventsResult> {
  const offset = query.offset ?? 0;
  const end = offset + (query.limit ?? 50);
  const critical = { ...query, priority: ['critical'] as ['critical'] };
  const open = { ...query, open_only: true };
  const [a, b, overlap] = await Promise.all([
    readPrefix(profile, activation, critical, end, current),
    readPrefix(profile, activation, open, end, current),
    eventsAPI
      .list(profile, activation, {
        ...critical,
        open_only: true,
        limit: 1,
        offset: 0,
      })
      .then((result) => sameActivation(result, profile, activation)),
  ]);
  if (a.code !== 'OK' || !a.data) return a;
  if (b.code !== 'OK' || !b.data) return b;
  if (overlap.code !== 'OK' || !overlap.data) return overlap;
  const rows = new Map<string, EventRow>();
  for (const row of a.data.rows.concat(b.data.rows)) rows.set(rowID(row), row);
  const total = Math.max(0, a.data.total + b.data.total - overlap.data.total);
  return {
    ...a,
    data: {
      ...a.data,
      rows: Array.from(rows.values()).sort(compareEvents).slice(offset, end),
      total,
      more: end < total,
    },
  };
}
