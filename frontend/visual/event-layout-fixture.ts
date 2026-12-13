import type { Device } from '../src/features/equipment/equipment-api';
import type { LogRow } from '../src/platform/wails/device-log';
import type {
  EventCounts,
  EventRow,
  EventsQueryInput,
} from '../src/platform/wails/events';
import { eventLayoutRows, eventSampleTime } from './event-layout-rows';
import { prepareMenuLayout } from './menu-layout-fixture';

export const EVENT_LAYOUT_CLOCK = '2026-11-19T17:20:40Z';

const portLogs: LogRow[] = [
  portLog(
    '19 11:15:08',
    'ether7-switch-centro link up (speed 100M, full duplex)',
  ),
  portLog('19 11:15:02', 'ether7-switch-centro link down'),
];

function portLog(at: string, message: string): LogRow {
  return {
    at: eventSampleTime(at),
    last_at: eventSampleTime(at),
    category: 'interface',
    severity: 'warning',
    message,
    event: 'PORT',
    repeat: 1,
  };
}

function portDetails(row: EventRow): EventRow {
  return {
    ...row,
    before: '1 Gbps',
    after: '100 Mbps',
    subject_kind: 'port',
    clients_basis: 'estimated',
    severity_reason:
      'Passam clientes por esta porta e a velocidade caiu para 10 % da anterior.',
    changes: [
      { item: 'Velocidade', before: '1 Gbps', after: '100 Mbps' },
      { item: 'Duplex', before: 'Completo', after: 'Completo' },
      { item: 'Link', before: 'Ativo', after: 'Ativo' },
      { item: 'Quedas do link', before: '3', after: '4' },
    ],
    details: {
      ...row.details,
      certainty: 'Confirmado em 2 leituras seguidas',
      cause: {
        label: 'Provável',
        text: 'O link caiu e voltou negociando 100 Mbps. É comum em cabo, conector ou porta com defeito.',
        checks: [
          'Confira o cabo e os conectores dos dois lados',
          'Veja se a porta do SW-NORTE também mostra 100 Mbps',
        ],
      },
      clients_note:
        'Sessões que passam por esta porta. Ninguém caiu; o tráfego fica limitado a 100 Mbps.',
      client_samples: [
        { login: 'cliente-0007', status: 'ONLINE', ap: 'AP-NORTE' },
        { login: 'cliente-0012', status: 'ONLINE', ap: 'AP-NORTE' },
        { login: 'cliente-0021', status: 'ONLINE', ap: 'AP-SUL' },
      ],
      timeline: [
        {
          at: eventSampleTime('19 11:15:02'),
          action: 'Link caiu',
          detail: 'ether7-switch-centro',
        },
        {
          at: eventSampleTime('19 11:15:08'),
          action: 'Link voltou',
          detail: '100 Mbps',
        },
        {
          at: eventSampleTime('19 11:15:10'),
          action: 'Evento aberto',
          detail: 'Velocidade menor que a de antes',
        },
        {
          at: eventSampleTime('19 11:15:40'),
          action: 'Confirmado',
          detail: '2.ª leitura igual',
        },
      ],
    },
    evidence: [
      ...[...portLogs].reverse().map((log) => ({
        at: log.at,
        source: 'router_log',
        summary: log.message,
      })),
      {
        at: eventSampleTime('19 11:15:40'),
        source: 'port_reading',
        summary: 'rate=100Mbps full-duplex=true',
      },
    ],
    earlier: [
      {
        started_at: eventSampleTime('02 09:14:00'),
        ended_at: eventSampleTime('02 09:20:00'),
        before: '1 Gbps',
        after: '100 Mbps',
      },
    ],
  };
}

function simpleDetails(row: EventRow): EventRow {
  const summary = row.details?.summary || '';
  return {
    ...row,
    state: 'point',
    last_seen_at: row.ended_at,
    confidence: 'confirmed',
    earlier: [],
    severity_reason: 'Prioridade padrão deste tipo de evento.',
    details: {
      ...row.details,
      timeline: [
        { at: row.ended_at, action: 'Falha de login', detail: row.subject },
      ],
    },
    evidence: [{ at: row.ended_at, source: row.source, summary }],
  };
}

function fixtureEventPage(scene: string, query: EventsQueryInput) {
  const all = eventLayoutRows().map((row) =>
    row.kind === 'PORT_SPEED' ? portDetails(row) : row,
  );
  const scoped = all.filter((row) => matchesEventScope(row, query, scene));
  const counts = countEvents(scoped);
  const filtered = scoped.filter((row) => matchesPriority(row, query));
  const start = query.offset || 0;
  const end = start + (query.limit || filtered.length);
  return {
    rows: filtered.slice(start, end),
    total: filtered.length,
    more: end < filtered.length,
    at: EVENT_LAYOUT_CLOCK,
    counts,
    devices: [...new Set(all.map((row) => row.device).filter(Boolean))].map(
      (name) => ({ id: name, name }),
    ),
  };
}

function matchesEventScope(
  row: EventRow,
  query: EventsQueryInput,
  scene: string,
) {
  if (query.event_id) return query.event_id === row.event_id;
  if (scene === 'r1213-04-sem-evento-grave' && row.severity !== 'low')
    return false;
  if (query.device_id && row.device_id !== query.device_id) return false;
  return !query.kind || row.kind === query.kind;
}

function countEvents(rows: EventRow[]) {
  const counts: EventCounts = { critical: 0, medium: 0, low: 0, open: 0 };
  for (const row of rows) {
    if (row.severity) counts[row.severity]++;
    if (row.state === 'open') counts.open++;
  }
  return counts;
}

function matchesPriority(row: EventRow, query: EventsQueryInput) {
  if (
    query.priority?.length &&
    row.severity &&
    !query.priority.includes(row.severity)
  )
    return false;
  return !query.open_only || row.state === 'open';
}

type ReadFixtureDevice = (
  profile: string,
  activation: string,
  id: string,
) => Promise<{ data: { device?: Device } }>;

function eventLogDevice(id: string, base: Device): Device {
  const center = id === 'CCR-CENTRO';
  const checkedAt = new Date(
    Date.now() - (center ? 12 : 31) * 1000,
  ).toISOString();
  return {
    ...base,
    id,
    name: id,
    address: center ? '192.0.2.1' : '192.0.2.2',
    group_path: center ? 'Região Centro' : 'Região Norte',
    pulse: {
      state: 'ONLINE',
      checked_at: checkedAt,
      since: checkedAt,
      last_reply: checkedAt,
    },
    result: base.result
      ? { ...base.result, identity: id, observed_at: checkedAt }
      : undefined,
  };
}

export function prepareEventLayout(scene: string, theme: string) {
  prepareMenuLayout(scene, theme);
  Date.now = () => Date.parse(EVENT_LAYOUT_CLOCK);
  const api = (
    window as unknown as {
      go: { presentation: { App: Record<string, unknown> } };
    }
  ).go.presentation.App;
  const result = (profile: string, activation: string, data: unknown) => ({
    code: 'OK',
    profile_id: profile,
    activation_id: activation,
    data,
  });
  const getEquipment = api.GetEquipment as ReadFixtureDevice;
  Object.assign(api, {
    GetEquipment: async (p: string, a: string, id: string) => {
      if (id !== 'CCR-CENTRO' && id !== 'CCR-NORTE')
        return getEquipment(p, a, id);
      const { data } = await getEquipment(p, a, 'CCR-CENTRO');
      return result(p, a, {
        device: data.device && eventLogDevice(id, data.device),
      });
    },
    ListEvents: async (p: string, a: string, query: EventsQueryInput) => {
      const data = fixtureEventPage(scene, query);
      if (query.event_id === 'fixture-login')
        data.rows = data.rows.map(simpleDetails);
      return result(p, a, data);
    },
    ListDeviceLog: async (
      p: string,
      a: string,
      query: { device_id?: string },
    ) => {
      const rows = query.device_id === 'CCR-CENTRO' ? portLogs : [];
      return result(p, a, { rows, total: rows.length });
    },
  });
}
