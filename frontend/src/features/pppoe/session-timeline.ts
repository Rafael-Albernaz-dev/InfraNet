import type {
  EventRow,
  LogRow,
  PPSessionHistory,
} from '../../platform/wails/presentation';
import { formatDuration } from '../equipment/network-format';
import { eventKindLabel } from '../monitoring/events-format';

export const transferKind = 'CPE_TRANSFERRED';
export const sources = ['Conexão', 'Log PPP', 'Evento'] as const;
type Source = (typeof sources)[number];
export type Occurrence = {
  at: string;
  kind: string;
  detail: string;
  duration?: string;
  connection?: PPSessionHistory;
  event?: EventRow;
  messages: string[];
  sources: Source[];
};

function duration(from: string, to: string) {
  const seconds = (Date.parse(to) - Date.parse(from)) / 1000;
  return seconds >= 0 ? formatDuration(seconds) : undefined;
}

function outage(row: PPSessionHistory) {
  if (row.still_out) return 'Ainda fora';
  if (row.outage_seconds != null)
    return 'fora ' + formatDuration(row.outage_seconds);
}
function connectionItems(row: PPSessionHistory): Occurrence[] {
  const { connected_at: start, disconnected_at: end } = row;
  const base: Occurrence = {
    at: start,
    kind: 'Entrou',
    detail: row.row?.address ? 'IP ' + row.row.address : '',
    sources: ['Conexão'],
    messages: [],
    duration:
      duration(start, end) ?? (!end && !row.still_out ? 'em curso' : undefined),
  };
  if (row.kind === 'gap')
    return [
      {
        ...base,
        kind: 'Sem leitura',
        detail:
          'O coletor não leu o concentrador. O que houve nesse intervalo não é conhecido.',
      },
    ];
  const items: Occurrence[] = [];
  if (start) items.push({ ...base, connection: row });
  if (end)
    items.push({
      at: end,
      kind: 'Queda',
      detail: row.reason,
      connection: row,
      sources: ['Conexão'],
      messages: [],
      duration: outage(row),
    });
  return items;
}

function logItem(row: LogRow): Occurrence {
  const text = row.message;
  const base = {
    at: row.at,
    messages: [text],
    sources: ['Log PPP'] as Source[],
    detail: '',
  };
  if (/authentication failed/i.test(text))
    return { ...base, kind: 'Senha recusada' };
  if (/\b(terminating|disconnected|logged out)\b/i.test(text)) {
    const reason = text.split(' - ')[1];
    const labels: Record<string, string> = {
      'peer is not responding': 'Sem resposta do roteador do cliente',
      'user request': 'Pedido do cliente',
    };
    return { ...base, kind: 'Queda', detail: labels[reason] || reason || '' };
  }
  if (/\b(authenticated|connected|logged in)\b/i.test(text))
    return { ...base, kind: 'Entrou' };
  return {
    ...base,
    kind: eventKindLabel(row.event) || 'Log PPP',
    detail: text,
  };
}

function eventDuration(event: EventRow) {
  if (event.kind === 'PPP_AUTH_REFUSED') return;
  const value = duration(event.started_at, event.ended_at);
  return event.kind === 'PPP_SESSION' && value ? 'fora ' + value : value;
}
function eventItem(event: EventRow): Occurrence {
  const names: Record<string, string> = {
    AP_CLIENTS_LOST: 'Queda coletiva no AP',
    PPP_SESSION: 'Queda',
    PPP_AUTH_REFUSED: 'Senha recusada',
    LOG_GAP: 'Sem leitura',
  };
  return {
    at: event.started_at,
    kind: names[event.kind] || eventKindLabel(event.kind),
    detail:
      event.reason_text ||
      event.details?.summary ||
      event.reason ||
      event.after,
    duration: eventDuration(event),
    event,
    messages: [],
    sources: ['Evento'],
  };
}

function merge(target: Occurrence, item: Occurrence) {
  target.connection ??= item.connection;
  target.event ??= item.event;
  target.messages.push(...item.messages);
  target.sources = sources.filter(
    (source) =>
      target.sources.includes(source) || item.sources.includes(source),
  );
  if (
    item.detail &&
    (item.event || !target.detail || /^Não informado/.test(target.detail))
  )
    target.detail = item.detail;
  if (item.connection && item.duration) target.duration = item.duration;
  target.duration ??= item.duration;
}

export function sessionTimeline(
  login: string,
  connections: PPSessionHistory[],
  logs: LogRow[],
  events: EventRow[],
) {
  // Log rows are already scoped by the concentrator's exact login query.
  const items = [
    ...connections
      .filter((c) => c.kind === 'gap' || (c.login || c.row?.login) === login)
      .flatMap(connectionItems),
    ...logs.map(logItem),
    ...events
      .filter((e) =>
        e.kind === transferKind
          ? e.before === login || e.after === login
          : e.subject === login,
      )
      .map(eventItem),
  ]
    .filter((item) => Number.isFinite(Date.parse(item.at)))
    .sort((a, b) => Date.parse(b.at) - Date.parse(a.at));
  const latest = new Map<string, Occurrence>();
  const rows: Occurrence[] = [];
  for (const item of items) {
    const last = latest.get(item.kind);
    if (last && Date.parse(last.at) - Date.parse(item.at) <= 60_000)
      merge(last, item);
    else {
      latest.set(item.kind, item);
      rows.push(item);
    }
  }
  return rows;
}
