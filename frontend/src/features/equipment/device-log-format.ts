import type { LogPeriod, LogRow } from '../../platform/wails/presentation';

export const DEVICE_LOG_PAGE_LIMIT = 500;

export const LOG_CATEGORIES: readonly { value: string; label: string }[] = [
  { value: '', label: 'Todas' },
  { value: 'ppp', label: 'PPP' },
  { value: 'interface', label: 'Interface' },
  { value: 'wireless', label: 'Sem fio' },
  { value: 'system', label: 'Sistema' },
  { value: 'access', label: 'Acesso' },
  { value: 'terminal', label: 'Terminal' },
  { value: 'config', label: 'Configuração' },
  { value: 'script', label: 'ERP e script' },
  { value: 'dhcp', label: 'DHCP' },
  { value: 'routing', label: 'Roteamento' },
];

export const LOG_PERIODS: readonly { value: LogPeriod; label: string }[] = [
  { value: '1h', label: 'Última hora' },
  { value: '24h', label: '24 h' },
  { value: '7d', label: '7 dias' },
  { value: '30d', label: '30 dias' },
  { value: '90d', label: '90 dias' },
];

export const DEVICE_LOG_FOOTER =
  'Lido do roteador a cada 1 min pela conexão aberta e guardado 90 dias neste computador ou no coletor. ' +
  'Linha repetida aparece uma vez, com quantas vezes. ' +
  'Login e MAC de cliente não saem daqui: a exportação sanitizada e a IA recebem o texto mascarado. ' +
  'O buffer do roteador guarda 1000 linhas em memória; o que ele escreveu logo antes de reiniciar ' +
  'só chega com o syslog remoto (L-COLETOR).';

const CATEGORY_LABELS: Record<string, string> = {
  ppp: 'PPP',
  interface: 'Interface',
  wireless: 'Sem fio',
  system: 'Sistema',
  access: 'Acesso',
  terminal: 'Terminal',
  config: 'Configuração',
  script: 'ERP e script',
  dhcp: 'DHCP',
  routing: 'Roteamento',
};

const SEVERITY_LABELS: Record<string, string> = {
  info: 'info',
  warning: 'aviso',
  error: 'erro',
};

const LOG_EVENT_LABELS: Record<string, string> = {
  PPP_SESSION: 'Queda PPPoE',
  PORT: 'Porta',
  VPN_DOWN: 'VPN caiu',
  LOGIN_FAILURE: 'Falha de login',
  DEVICE_ACCESS: 'Acesso ao equipamento',
  TERMINAL_ACTIVITY: 'Terminal',
  CONFIG_CHANGE: 'Mudança de configuração',
  SCRIPT_ERROR: 'Erro de script',
  PORT_COLLISION: 'Porta com colisão',
  WIRELESS_DROP: 'CPE caiu do rádio',
  POWER_REBOOT: 'Reinício por falta de energia',
};

export function logCategoryLabel(category: string): string {
  return CATEGORY_LABELS[category] || category || '—';
}

export function logSeverityLabel(severity: string): string {
  return SEVERITY_LABELS[severity] || severity || '—';
}

export function logEventLabel(event: string): string {
  return LOG_EVENT_LABELS[event] || event;
}

export function logRepeatText(repeat: number): string {
  return repeat > 1 ? `${repeat} vezes` : '—';
}

export function logWhenStamp(row: LogRow): string {
  return row.last_at || row.at;
}

export function logWhenText(row: LogRow): string {
  const stamp = logWhenStamp(row);
  if (!stamp || !Number.isFinite(Date.parse(stamp))) return '—';
  return new Date(stamp)
    .toLocaleString('pt-BR', {
      day: '2-digit',
      month: '2-digit',
      hour: '2-digit',
      minute: '2-digit',
      second: '2-digit',
    })
    .replace(',', '');
}

export function logRowKey(row: LogRow, index: number): string {
  return [
    row.at,
    row.last_at,
    row.category,
    row.severity,
    row.message,
    index,
  ].join('|');
}
