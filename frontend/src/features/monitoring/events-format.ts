import type {
  EventDevice,
  EventPeriod,
  EventRow,
} from '../../platform/wails/presentation';
import {
  formatAge,
  formatDate,
  formatDuration,
} from '../equipment/network-format';
import { interfaceDisplayName } from '../equipment/network-pulse-context';

export const EVENTS_PAGE_LIMIT = 500;

export const EVENT_PERIODS: { value: EventPeriod; label: string }[] = [
  { value: '24h', label: 'Últimas 24 h' },
  { value: '7d', label: '7 dias' },
  { value: '30d', label: '30 dias' },
  { value: '1y', label: '1 ano' },
];

export const PORT_KINDS = new Set([
  'PORT_DOWN',
  'PORT_UP',
  'PORT_SPEED',
  'PORT_CHANGE',
]);

export const EVENT_KIND_OPTIONS: { value: string; label: string }[] = [
  { value: 'OFFLINE', label: 'OFFLINE' },
  { value: 'PPP_SESSION', label: 'Queda PPPoE' },
  { value: 'PORT', label: 'Porta' },
  { value: 'AP_CLIENTS_LOST', label: 'AP perdeu clientes' },
  { value: 'AP_CHANGED', label: 'Cliente trocou de AP' },
  { value: 'NO_NETWORK', label: 'Coletor sem rede' },
  { value: 'NO_EDGE_ACCESS', label: 'Sem acesso pela borda' },
  { value: 'WALLET_REMOVED', label: 'Saiu da carteira' },
  { value: 'FIRMWARE', label: 'Firmware' },
  { value: 'IDENTITY', label: 'Nome' },
  { value: 'MODEL', label: 'Modelo' },
  { value: 'REBOOT', label: 'Reinício' },
  { value: 'REPLACED', label: 'Equipamento substituído' },
  { value: 'COLLECTION_GAP', label: 'Lacuna de coleta' },
  { value: 'LOG_GAP', label: 'Log incompleto' },
];

export const EVENT_SOURCE_OPTIONS: { value: string; label: string }[] = [
  { value: 'collector', label: 'coletor' },
  { value: 'router_log', label: 'log do roteador' },
  { value: 'inferred', label: 'inferido' },
];

export const EVENTS_FOOTER =
  'Formato único para todo evento: quem, o quê, quando, antes/depois, motivo e fonte. ' +
  'Guardados por 1 ano. "Coletor sem rede" é um evento só: nenhum equipamento conta queda nesse período. ' +
  'A queda do cliente traz o motivo do log do concentrador.';

const KIND_LABELS: Record<string, string> = {
  OFFLINE: 'OFFLINE',
  PPP_SESSION: 'Queda PPPoE',
  PORT_DOWN: 'Porta',
  PORT_UP: 'Porta',
  PORT_SPEED: 'Porta',
  PORT_CHANGE: 'Porta',
  AP_CLIENTS_LOST: 'AP perdeu clientes',
  AP_CHANGED: 'Cliente trocou de AP',
  NO_NETWORK: 'Coletor sem rede',
  NO_EDGE_ACCESS: 'Sem acesso pela borda',
  WALLET_REMOVED: 'Saiu da carteira',
  FIRMWARE: 'Firmware',
  IDENTITY: 'Nome',
  MODEL: 'Modelo',
  REBOOT: 'Reinício',
  REPLACED: 'Equipamento substituído',
  COLLECTION_GAP: 'Lacuna de coleta',
  LOG_GAP: 'Log incompleto',
};

const SOURCE_LABELS: Record<string, string> = {
  collector: 'coletor',
  router_log: 'log do roteador',
  inferred: 'inferido',
};

const STATIC_DETAILS: Record<string, string> = {
  OFFLINE: 'Sem resposta ao ping',
  PORT_DOWN: 'Link caiu',
  WALLET_REMOVED: 'Cadastro removido do roteador',
  REBOOT: 'Tempo ligado voltou a zero',
  REPLACED: 'Número de série mudou',
  PORT_CHANGE: '—',
  COLLECTION_GAP: '—',
  LOG_GAP: '—',
};

const ARROW_KINDS = new Set(['AP_CHANGED', 'FIRMWARE', 'IDENTITY', 'MODEL']);

export function eventKindLabel(kind: string): string {
  return KIND_LABELS[kind] || kind || '—';
}

export function eventSourceLabel(source: string): string {
  return SOURCE_LABELS[source] || source || '—';
}

export function matchesEventKindFilter(
  rowKind: string,
  filter: string,
): boolean {
  if (!filter) return true;
  if (filter === 'PORT') return PORT_KINDS.has(rowKind);
  return rowKind === filter;
}

function formatArrow(before: string, after: string): string {
  const from = before.trim();
  const to = after.trim();
  if (from && to) return `${from} → ${to}`;
  return from || to || '—';
}

function formatClientsLost(before: string, after: string): string {
  const peak = Number(before);
  const current = Number(after);
  if (
    before.trim() !== '' &&
    after.trim() !== '' &&
    Number.isInteger(peak) &&
    Number.isInteger(current) &&
    peak > 0 &&
    current >= 0 &&
    peak >= current
  ) {
    return `${peak - current} de ${peak} clientes saíram em 2 min`;
  }
  return formatArrow(before, after);
}

function formatNetworkEventReason(row: EventRow): string {
  const reason = row.reason.trim();
  if (reason === 'local_offline') {
    return 'Este computador está sem conexão de rede.';
  }
  if (reason === 'no_reply') {
    return 'Nenhum equipamento monitorado respondeu.';
  }
  if (reason === 'edge_silent') {
    return 'Nenhum roteador de borda responde.';
  }
  if (reason === 'vpn_down' || reason.startsWith('vpn_down:')) {
    const suffix = reason.startsWith('vpn_down:')
      ? reason.slice('vpn_down:'.length).trim()
      : '';
    const iface = suffix || row.subject.trim();
    if (iface)
      return `${interfaceDisplayName(iface)} desligada neste computador.`;
    return 'Conexão VPN desligada neste computador.';
  }
  if (reason) return reason;
  if (row.kind === 'NO_NETWORK') {
    return 'Nenhum equipamento monitorado respondeu.';
  }
  return 'Nenhum roteador de borda responde.';
}

export function eventDetailText(row: EventRow): string {
  if (row.kind in STATIC_DETAILS) return STATIC_DETAILS[row.kind];
  if (row.kind === 'PPP_SESSION') {
    return row.reason.trim() || 'Não informado nesta leitura';
  }
  if (row.kind === 'PORT_UP') {
    const speed = row.after.trim();
    return speed ? `Link subiu (${speed})` : 'Link subiu';
  }
  if (row.kind === 'PORT_SPEED') {
    const transition = formatArrow(row.before, row.after);
    return transition === '—'
      ? 'Velocidade alterada'
      : `Velocidade ${transition}`;
  }
  if (row.kind === 'AP_CLIENTS_LOST') {
    return formatClientsLost(row.before, row.after);
  }
  if (ARROW_KINDS.has(row.kind)) {
    return formatArrow(row.before, row.after);
  }
  if (row.kind === 'NO_NETWORK' || row.kind === 'NO_EDGE_ACCESS') {
    return formatNetworkEventReason(row);
  }
  return row.reason.trim() || formatArrow(row.before, row.after);
}

export function eventTimestamp(row: EventRow): string {
  if (row.kind === 'PPP_SESSION') return row.ended_at || row.started_at;
  return row.started_at || row.ended_at;
}

export function eventWhenText(row: EventRow): string {
  const stamp = eventTimestamp(row);
  if (!stamp || !Number.isFinite(Date.parse(stamp))) return '—';
  return formatDate(stamp);
}

export function eventDurationSeconds(row: EventRow): number | undefined {
  if (!row.started_at || !row.ended_at) return undefined;
  const start = Date.parse(row.started_at);
  const end = Date.parse(row.ended_at);
  if (!Number.isFinite(start) || !Number.isFinite(end) || end <= start) {
    return undefined;
  }
  return (end - start) / 1000;
}

export function eventDurationText(row: EventRow): string {
  const seconds = eventDurationSeconds(row);
  return seconds === undefined ? '—' : formatDuration(seconds);
}

export function eventRowKey(row: EventRow, index: number): string {
  return [
    row.kind,
    row.device_id,
    row.subject,
    row.started_at,
    row.ended_at,
    index,
  ].join('|');
}

const nameCollator = new Intl.Collator('pt-BR', { sensitivity: 'base' });

export function eventDeviceOptions(
  devices: EventDevice[] | undefined,
  rows: EventRow[],
): { value: string; label: string }[] {
  const map = new Map<string, string>();
  for (const device of devices || []) {
    if (device.id) map.set(device.id, device.name || device.id);
  }
  for (const row of rows) {
    if (row.device_id && !map.has(row.device_id)) {
      map.set(row.device_id, row.device || row.device_id);
    }
  }
  return Array.from(map.entries())
    .sort(([, a], [, b]) => nameCollator.compare(a, b))
    .map(([value, label]) => ({ value, label }));
}

export function eventBlockAge(at?: string): string {
  if (!at || !Number.isFinite(Date.parse(at))) return '';
  return formatAge(at);
}
