import type {
  CollectorDeviceReadHealth,
  CollectorReadHealth,
  CollectorServerResources,
} from '../../platform/wails/collector';
import { formatAge, formatDate } from '../equipment/network-format';

const ROLE_LABELS: Record<string, string> = {
  concentrator: 'Concentrador',
  ap: 'AP',
  cpe: 'CPE',
  ptp: 'PTP',
  switch: 'Switch',
  power: 'Monitor de energia',
  edge: 'Borda',
  other: 'Outro',
};

const FAULT_LABELS: Record<string, string> = {
  timeout: 'Tempo esgotado',
  lost: 'Conexão perdida',
  disconnected: 'Conexão perdida',
  refused: 'Senha recusada',
  key_changed: 'Chave SSH mudou',
  negotiation_failed: 'Falha na negociação SSH',
  auth_method_unsupported: 'Método de login sem suporte',
};

export function formatPercentBR(value: number): string {
  if (!Number.isFinite(value)) return '—';
  const clamped = Math.max(0, Math.min(100, value));
  if (clamped >= 99.95) {
    return '100 %';
  }
  return `${clamped.toFixed(1).replace('.', ',')} %`;
}

export function formatSecondsBR(ms: number): string {
  if (!Number.isFinite(ms) || ms <= 0) return '—';
  return `${(ms / 1000).toFixed(1).replace('.', ',')} s`;
}

export function deviceRoleLabel(role: string): string {
  return ROLE_LABELS[role] || role || '—';
}

export function readFaultLabel(fault: string): string {
  if (!fault) return 'Erro de leitura';
  return FAULT_LABELS[fault] || fault;
}

export function isProblemDevice(device: CollectorDeviceReadHealth): boolean {
  return device.status !== 'ok' && device.status !== 'ping_only';
}

export function formatLast24hLine(health: CollectorReadHealth): string {
  const pingPct =
    health.ping_24h.found > 0
      ? formatPercentBR(
          (health.ping_24h.successes * 100) / health.ping_24h.found,
        )
      : '—';
  const readPct =
    health.metric_24h.expected > 0
      ? formatPercentBR(
          (health.metric_24h.successes * 100) / health.metric_24h.expected,
        )
      : '—';
  const gaps = health.metric_24h.gaps;
  const gapWord = gaps === 1 ? 'lacuna' : 'lacunas';
  const exp = health.explained_gaps;
  const expWord = exp === 1 ? 'explicada' : 'explicadas';
  const gapPart =
    gaps > 0 ? `${gaps} ${gapWord}, ${exp} ${expWord}` : '0 lacunas';
  const ping = health.ping_24h;
  const missed = ping.found - ping.successes;
  const detail =
    ping.expected > 0
      ? ` (${missed} sem resposta, ${ping.gaps} sem amostra)`
      : '';
  return `Ping ${pingPct}${detail} · leituras ${readPct} · ${gapPart}`;
}

export function formatGapReasons(h: CollectorReadHealth) {
  const r = h.gap_reasons;
  if (!r) return 'Motivos não disponíveis nesta leitura';
  return [
    `Coletor parado ou sem amostras na empresa (${r.no_samples})`,
    `equipamento sem resposta (${r.offline})`,
    `leitura falhando (${r.read_failing})`,
    `sem motivo confirmado (${r.unknown})`,
  ].join(' · ');
}

export function formatQueueLine(health: CollectorReadHealth): string {
  const base = `${health.queue_pending} aguardando`;
  if (health.slowest_ms <= 0) return base;
  const slowest = formatSecondsBR(health.slowest_ms);
  if (health.slowest_device) {
    return `${base} · leitura mais lenta ${slowest} (${health.slowest_device})`;
  }
  return `${base} · leitura mais lenta ${slowest}`;
}

function formatMiB(bytes: number): string {
  if (bytes <= 0) return '—';
  return `${Math.round(bytes / (1024 * 1024))} MiB`;
}

function formatMB(bytes: number): string {
  if (bytes <= 0) return '—';
  const mb = bytes / (1000 * 1000);
  if (mb < 1) return `${Math.max(1, Math.round(bytes / 1000))} KB`;
  return `${Math.round(mb)} MB`;
}

function formatGB(bytes: number): string {
  if (bytes <= 0) return '—';
  const gb = bytes / (1000 * 1000 * 1000);
  if (gb < 1) return `${Math.round(bytes / (1000 * 1000))} MB`;
  return `${Math.round(gb)} GB`;
}

export function formatServerLine(server: CollectorServerResources): string {
  const cpu = `${Math.round(Math.max(0, server.cpu_percent))} % de um núcleo`;
  const mem = formatMiB(server.memory_bytes);
  const db = formatMB(server.db_bytes);
  const disk = formatGB(server.disk_free_bytes);
  return `Processador ${cpu} · memória ${mem} · banco ${db} · disco ${disk} livres`;
}

export function formatDeviceLastRead(
  device: CollectorDeviceReadHealth,
): string {
  if (device.status === 'ping_only' || !device.last_read_at) return '—';
  const parsed = Date.parse(device.last_read_at);
  if (!Number.isFinite(parsed)) return device.last_read_at;
  if (device.status === 'offline' || device.status === 'no_access') {
    return formatDate(device.last_read_at);
  }
  const ageSec = Math.max(0, (Date.now() - parsed) / 1000);
  if (ageSec < 3600) return formatAge(device.last_read_at);
  return formatDate(device.last_read_at);
}

export function formatDeviceSuccess24h(
  device: CollectorDeviceReadHealth,
): string {
  if (!device.has_success_24h) return '—';
  const pct = formatPercentBR(device.success_24h_pct);
  return device.ping_only ? `${pct} do ping` : pct;
}

export function formatDeviceGaps24h(device: CollectorDeviceReadHealth): string {
  if (!device.has_gaps_24h) return '—';
  return String(device.gaps_24h);
}

export function formatDeviceCommonError(
  device: CollectorDeviceReadHealth,
): string {
  if (device.status === 'offline') return 'Sem resposta ao ping';
  if (device.status === 'no_access') {
    return `${readFaultLabel(device.common_error || 'refused')} · não tenta de novo`;
  }
  if (!device.common_error || device.common_error_count <= 0) return '—';
  const label = readFaultLabel(device.common_error);
  if (device.status === 'failing' || device.common_error_window === '12h') {
    return `${label} · ${device.common_error_count}× em 12 h`;
  }
  return `${label} · ${device.common_error_count}×`;
}
