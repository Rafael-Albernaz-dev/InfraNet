import { expect, it } from 'vitest';
import { sessionTimeline } from './session-timeline';
import type {
  EventRow,
  LogRow,
  PPSessionHistory,
} from '../../platform/wails/presentation';

const at = '2026-11-06T10:00:00Z';
const event = {
  subject: 'alice',
  kind: 'PPP_SESSION',
  started_at: at,
  reason: 'Sem resposta',
  event_id: 'event',
} as EventRow;
const log = {
  at: '2026-11-06T10:00:59Z',
  message: '<alice>: terminating... - peer is not responding',
} as LogRow;
const connection = {
  login: 'alice',
  kind: 'session',
  disconnected_at: '2026-11-06T10:01:00Z',
  outage_seconds: 89,
} as PPSessionHistory;

it('merges a drop across three sources through 60 s and preserves raw lines', () => {
  const rows = sessionTimeline(
    'alice',
    [connection],
    [log, { ...log, message: '<alice>: disconnected' }],
    [event],
  );
  expect(rows).toHaveLength(1);
  expect(rows[0]).toMatchObject({
    kind: 'Queda',
    sources: ['Conexão', 'Log PPP', 'Evento'],
    event,
    messages: [log.message, '<alice>: disconnected'],
  });
});
it('keeps distinct types and drops over a minute apart without mixing logins', () => {
  const rows = sessionTimeline(
    'alice',
    [{ ...connection, disconnected_at: '2026-11-06T10:01:01Z' }],
    [{ ...log, message: '<alice>: connected' }],
    [event, { ...event, subject: 'bob', kind: 'PPP_AUTH_REFUSED' }],
  );
  expect(rows.map((r) => r.kind)).toEqual(['Queda', 'Entrou', 'Queda']);
});
it('includes a CPE transfer only on both ends of the transfer', () => {
  const transfer = {
    ...event,
    kind: 'CPE_TRANSFERRED',
    subject: 'device-009',
    before: 'alice',
    after: 'bob',
  };
  for (const login of ['alice', 'bob'])
    expect(sessionTimeline(login, [], [], [transfer])[0].kind).toBe(
      'CPE transferida',
    );
  expect(sessionTimeline('device-009', [], [], [transfer])).toEqual([]);
});
