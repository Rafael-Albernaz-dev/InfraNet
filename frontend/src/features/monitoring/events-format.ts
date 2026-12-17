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

export const EVENT_SOURCE_OPTIONS: { value: string; label: string }[] = [
  { value: 'collector', label: 'coletor' },
  { value: 'router_log', label: 'log do roteador' },
  { value: 'terminal', label: 'terminal' },
  { value: 'inferred', label: 'inferido' },
];

export const DEVICE_EVENTS_NOTE =
  'Os eventos deste equipamento: os mesmos de Eventos, já filtrados por ele. Inclui vínculo, desvínculo e senha recusada.';

export const EVENTS_FOOTER =
  'Duplo clique numa linha mostra o que aconteceu, quem foi afetado e a prova. ' +
  'A lista abre com Crítico e Médio. Baixo fica guardado e aparece com um clique. Guardados por 1 ano.';

const KIND_LABELS: Record<string, string> = {
  OFFLINE: 'OFFLINE',
  ONLINE: 'Voltou a responder',
  BURST: 'Queda massiva',
  STORAGE_LIMIT: 'Limite de armazenamento',
  CPU_HIGH: 'CPU alta',
  PORT_FLAPPING: 'Porta oscilando',
  LATENCY_HIGH: 'Latência alta',
  PACKET_LOSS: 'Perda de pacotes',
  SECTOR_EMPTY: 'Setor sem clientes',
  AP_FULL: 'Painel lotado',
  PPP_AUTH_REFUSED: 'Senha PPPoE recusada',
  CONFIG_CHANGED: 'Configuração mudou de fato',
  CLIENT_FLAPPING: 'Cliente caiu várias vezes',
  ANOMALY: 'Anomalia',
  HEALTH_SPIKE: 'Pico de uso',
  LIVE_READ_REQUEST: 'Pedido de leitura ao vivo',
  CPE_IP_CHANGED: 'IP da CPE mudou',
  CPE_TRANSFERRED: 'CPE transferida',
  CPE_LINK_CORRECTED: 'Vínculo da CPE corrigido',
  CPE_KEY_ACCEPTED: 'Chave da CPE aceita',
  CPE_AUTH_REFUSED: 'Senha da CPE recusada',
  LIVE_READ_COMPLETED: 'Leitura ao vivo concluída',
  LIVE_READ_FAILED: 'Falha na leitura ao vivo',
  PPP_SESSION: 'Queda PPPoE',
  PORT_DOWN: 'Link da porta caiu',
  PORT_UP: 'Link da porta voltou',
  PORT_SPEED: 'Velocidade da porta mudou',
  PORT_CHANGE: 'Porta mudou',
  PORT_COLLISION: 'Porta com colisão',
  LOGIN_FAILURE: 'Falha de login',
  DEVICE_ACCESS: 'Acesso ao equipamento',
  TERMINAL_ACTIVITY: 'Terminal',
  CONFIG_CHANGE: 'Mudança de configuração',
  RADIUS_FALLBACK: 'Contingência do RADIUS',
  SCRIPT_ERROR: 'Erro de script',
  VPN_DOWN: 'VPN caiu',
  WIRELESS_DROP: 'CPE caiu do rádio',
  POWER_REBOOT: 'Reinício por falta de energia',
  AP_CLIENTS_LOST: 'AP perdeu clientes',
  AP_CHANGED: 'Cliente trocou de AP',
  CPE_LINKED_BY_MAC: 'CPE vinculada pelo MAC',
  NO_NETWORK: 'Coletor sem rede',
  NO_EDGE_ACCESS: 'Sem acesso pela borda',
  EDGE_NO_RESPONSE: 'Borda sem resposta',
  GATEWAY_NO_RESPONSE: 'Gateway do servidor sem resposta',
  WALLET_REMOVED: 'Saiu da carteira',
  FIRMWARE: 'Firmware',
  IDENTITY: 'Nome',
  MODEL: 'Modelo',
  REBOOT: 'Reinício',
  REPLACED: 'Equipamento substituído',
  COLLECTION_GAP: 'Lacuna de coleta',
  READ_FAILING: 'Leitura falhando',
  LOG_GAP: 'Log incompleto',
};

export const EVENT_KIND_OPTIONS = [
  { value: 'PORT', label: 'Porta' },
  ...Object.entries(KIND_LABELS).map(([value, label]) => ({ value, label })),
];

const SOURCE_LABELS: Record<string, string> = {
  collector: 'coletor',
  port_reading: 'leitura da porta',
  router_log: 'log do roteador',
  terminal: 'terminal',
  inferred: 'inferido',
};

const STATIC_DETAILS: Record<string, string> = {
  OFFLINE: 'Sem resposta ao ping',
  PORT_DOWN: 'Link caiu',
  PORT_COLLISION: 'Colisão tardia, duplex errado?',
  POWER_REBOOT: 'Provável falta de energia',
  WALLET_REMOVED: 'Cadastro removido do roteador',
  REBOOT: 'Tempo ligado voltou a zero',
  REPLACED: 'Número de série mudou',
  COLLECTION_GAP: '—',
};

const ACCESS_SERVICES: Record<string, string> = {
  winbox: 'WinBox',
  api: 'API',
  'api-ssl': 'API-SSL',
  ssh: 'SSH',
  web: 'Web',
  www: 'Web',
  'www-ssl': 'Web',
  telnet: 'Telnet',
  ftp: 'FTP',
};

const WIRELESS_REASONS: Record<string, string> = {
  'extensive data loss': 'Perda de dados extensa',
  'received deauth: sending station leaving': 'Desautenticada pela estação',
  disassociated: 'Desassociada',
};

const ARROW_KINDS = new Set(['AP_CHANGED', 'FIRMWARE', 'IDENTITY', 'MODEL']);

export function eventKindLabel(kind: string): string {
  return KIND_LABELS[kind] || 'Outro evento';
}

function portSpeedBps(value: string): number {
  const match = /^([0-9]+(?:[.,][0-9]+)?)\s*([kmg])(?:bps)?(?:\s|$)/i.exec(
    value.trim(),
  );
  if (!match) return NaN;
  const scale: Record<string, number> = { k: 1e3, m: 1e6, g: 1e9 };
  return Number(match[1].replace(',', '.')) * scale[match[2].toLowerCase()];
}

export function eventTitle(row: EventRow): string {
  if (
    row.kind === 'PORT_SPEED' &&
    portSpeedBps(row.after) < portSpeedBps(row.before)
  ) {
    return 'Velocidade da porta caiu';
  }
  return eventKindLabel(row.kind);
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
  if (reason === 'gateway_silent') {
    return 'Gateway do servidor sem resposta.';
  }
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

function appendEventCount(text: string, count?: number): string {
  const total = count ?? 1;
  if (total <= 1 || text.includes(`${total} vezes`)) return text;
  if (!text || text === '—') return `${total} vezes`;
  return `${text} · ${total} vezes`;
}

function formatLoginFailure(row: EventRow): string {
  const total = row.count ?? 1;
  if (total <= 1) return 'Senha recusada';
  if (row.started_at && Number.isFinite(Date.parse(row.started_at))) {
    return `Senha recusada · ${total} vezes desde ${formatDate(row.started_at)}`;
  }
  return `Senha recusada · ${total} vezes`;
}

function formatAccessService(raw: string): string {
  const clean = raw.trim();
  if (!clean) return '';
  return ACCESS_SERVICES[clean.toLowerCase()] || clean;
}

function formatDeviceAccess(row: EventRow): string {
  const from = row.before.trim();
  const via = formatAccessService(row.after);
  let base = 'Acesso ao equipamento';
  if (from && via) base = `Entrou de ${from} pelo ${via}`;
  else if (from) base = `Entrou de ${from}`;
  else if (via) base = `Entrou pelo ${via}`;
  return appendEventCount(base, row.count);
}

function formatConfigPart(n: number, singular: string, plural: string): string {
  return `${n} ${n === 1 ? singular : plural}`;
}

function formatConfigChange(row: EventRow): string {
  const raw = row.after.trim();
  const added = /\badded=(\d+)\b/.exec(raw);
  const removed = /\bremoved=(\d+)\b/.exec(raw);
  const changed = /\bchanged=(\d+)\b/.exec(raw);
  if (added || removed || changed) {
    const parts: string[] = [];
    const a = Number(added?.[1] || 0);
    const r = Number(removed?.[1] || 0);
    const c = Number(changed?.[1] || 0);
    if (a > 0) parts.push(formatConfigPart(a, 'adicionado', 'adicionados'));
    if (r > 0) parts.push(formatConfigPart(r, 'removido', 'removidos'));
    if (c > 0) parts.push(formatConfigPart(c, 'trocado', 'trocados'));
    if (parts.length) return parts.join(', ');
  }
  return appendEventCount(raw || 'Configuração alterada', row.count);
}

function formatRadiusFallback(row: EventRow): string {
  const raw = row.after.trim();
  const ligou = /\bligou=(\d+)\b/.exec(raw);
  const desligou = /\bdesligou=(\d+)\b/.exec(raw);
  if (ligou || desligou) {
    const on = Number(ligou?.[1] || 0);
    const off = Number(desligou?.[1] || 0);
    const noun = on === 1 ? 'cadastro local' : 'cadastros locais';
    return `Ligou ${on} ${noun} · desligou ${off}`;
  }
  return appendEventCount(raw || 'Contingência do RADIUS', row.count);
}

function formatScriptError(row: EventRow): string {
  const text = row.after.trim() || row.reason.trim() || 'Erro de script';
  return appendEventCount(text, row.count);
}

function formatVpnDown(row: EventRow): string {
  const raw = (row.after || row.reason).trim();
  const lower = raw.toLowerCase();
  let text = raw || 'Conexão encerrada';
  if (lower === 'peer is not responding') {
    text = 'O outro lado parou de responder';
  } else if (lower === 'disconnected') {
    text = 'O outro lado encerrou a conexão';
  }
  return appendEventCount(text, row.count);
}

function formatWirelessDrop(row: EventRow): string {
  const rawReason = row.before.trim();
  const reason = rawReason
    ? WIRELESS_REASONS[rawReason.toLowerCase()] || rawReason
    : '';
  const rawSignal = row.after.trim();
  let signal = '';
  if (rawSignal) {
    signal = /dbm$/i.test(rawSignal)
      ? `sinal ${rawSignal}`
      : `sinal ${rawSignal} dBm`;
  }
  const parts = [reason, signal].filter(Boolean);
  const base = parts.length ? parts.join(' · ') : 'Desconectada do rádio';
  return appendEventCount(base, row.count);
}

function formatClockHourMinute(iso: string): string {
  const clean = iso.trim();
  if (!clean || !Number.isFinite(Date.parse(clean))) return '';
  return new Date(clean).toLocaleTimeString('pt-BR', {
    hour: '2-digit',
    minute: '2-digit',
  });
}

function formatLogGap(row: EventRow): string {
  const from = formatClockHourMinute(row.before);
  const to = formatClockHourMinute(row.after);
  if (from && to) return `Faltam linhas entre ${from} e ${to}`;
  return '—';
}

const LOG_DETAIL_FORMATTERS: Record<string, (row: EventRow) => string> = {
  LOGIN_FAILURE: formatLoginFailure,
  DEVICE_ACCESS: formatDeviceAccess,
  TERMINAL_ACTIVITY: (row) => row.after,
  CONFIG_CHANGE: formatConfigChange,
  RADIUS_FALLBACK: formatRadiusFallback,
  SCRIPT_ERROR: formatScriptError,
  VPN_DOWN: formatVpnDown,
  WIRELESS_DROP: formatWirelessDrop,
  LOG_GAP: formatLogGap,
};

function formatPortSpeedChange(row: EventRow): string {
  const transition = formatArrow(row.before, row.after);
  if (transition === '—') return 'Velocidade alterada';
  if (
    row.state === 'open' &&
    portSpeedBps(row.after) < portSpeedBps(row.before)
  ) {
    return transition;
  }
  return `Velocidade ${transition}`;
}

function baseEventDetail(row: EventRow): string {
  if (row.kind === 'OFFLINE' && row.reason === 'in_maintenance') {
    return 'Em manutenção';
  }
  if (row.kind in STATIC_DETAILS) return STATIC_DETAILS[row.kind];
  if (row.kind === 'PPP_SESSION') {
    return row.reason.trim() || 'Não informado nesta leitura';
  }
  if (row.kind === 'PORT_UP') {
    const speed = row.after.trim();
    return speed ? `Link subiu (${speed})` : 'Link subiu';
  }
  if (row.kind === 'PORT_SPEED' || row.kind === 'PORT_CHANGE') {
    return formatPortSpeedChange(row);
  }
  if (row.kind === 'AP_CLIENTS_LOST') {
    return formatClientsLost(row.before, row.after);
  }
  if (ARROW_KINDS.has(row.kind)) {
    return formatArrow(row.before, row.after);
  }
  return row.reason.trim() || formatArrow(row.before, row.after);
}

const READ_FAILING_PLURAL: Record<string, string> = {
  timeout: 'tempos esgotados',
  lost: 'conexões perdidas',
};

function formatReadFailing(row: EventRow): string {
  const count = row.count ?? 1;
  const fault = row.after.trim();
  const label = READ_FAILING_PLURAL[fault] || fault || 'falhas de leitura';
  const win = row.before.trim() === '12h' ? ' em 12 h' : '';
  const open = !row.ended_at;
  if (open) {
    return `${count} ${label}${win}; o ping segue normal. Some quando a leitura voltar`;
  }
  return `${count} ${label}${win}`;
}

const NETWORK_DETAILS: Record<string, (row: EventRow) => string> = {
  NO_NETWORK: formatNetworkEventReason,
  NO_EDGE_ACCESS: formatNetworkEventReason,
  EDGE_NO_RESPONSE: () =>
    'A borda parou de responder; os equipamentos internos seguem medidos.',
  GATEWAY_NO_RESPONSE: () => 'Os equipamentos continuam sendo medidos.',
  READ_FAILING: formatReadFailing,
};

const DETECTOR_DETAILS: Record<string, (row: EventRow) => string> = {
  PORT_FLAPPING: (row) => `${row.count ?? 1} quedas de link`,
  LATENCY_HIGH: () => 'Latência média acima de 150 ms',
  PACKET_LOSS: () => 'Perda acima de 20%',
  SECTOR_EMPTY: () => 'Duas leituras com zero clientes',
  AP_FULL: () => 'Ocupação acima do limite de aviso',
  CLIENT_FLAPPING: (row) => `${row.count ?? 1} quedas da sessão PPPoE`,
  PPP_AUTH_REFUSED: (row) => `${row.count ?? 1} recusas de autenticação`,
  CPU_HIGH: () => 'CPU acima de 90%',
  CONFIG_CHANGED: () => 'Diferença entre versões salvas',
};

export function eventDetailText(row: EventRow): string {
  if (row.details?.summary) return row.details.summary;
  const detector = row.event_id?.startsWith('detector:')
    ? DETECTOR_DETAILS[row.kind]
    : undefined;
  const formatter =
    detector || LOG_DETAIL_FORMATTERS[row.kind] || NETWORK_DETAILS[row.kind];
  if (formatter) return formatter(row);
  return appendEventCount(baseEventDetail(row), row.count);
}

export function eventTimestamp(row: EventRow): string {
  if (row.kind === 'PPP_SESSION' || (row.count ?? 1) > 1) {
    return row.ended_at || row.started_at;
  }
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
  if (
    row.state === 'open' ||
    (!row.state && row.kind === 'READ_FAILING' && !row.ended_at)
  )
    return 'em curso';
  const seconds = eventDurationSeconds(row);
  return seconds === undefined ? '—' : formatDuration(seconds);
}

export function eventRowKey(row: EventRow, index: number): string {
  return (
    row.event_id ||
    [
      row.kind,
      row.device_id,
      row.subject,
      row.started_at,
      row.ended_at,
      index,
    ].join('|')
  );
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
