import type { ChartThreshold } from '../../shared/ui/Chart';
import type {
  MonitoringBucketPoint,
  MonitoringSeriesKind,
  MonitoringWindow,
} from '../../platform/wails/monitoring';

export const MONITORING_WINDOWS: [MonitoringWindow, string][] = [
  ['10m', 'Ao vivo'],
  ['1h', '1 h'],
  ['24h', '24 h'],
  ['7d', '7 dias'],
  ['30d', '30 dias'],
];

export type ActiveChartRange = {
  title: string;
  window: MonitoringWindow;
  zoom?: [number, number] | null;
};

export function windowPointHint(span: MonitoringWindow): string {
  switch (span) {
    case '10m':
    case '1h':
      return '10 s';
    case '7d':
      return '5 min';
    case '30d':
      return '1 h';
    default:
      return '1 min';
  }
}

export function windowLabel(span: MonitoringWindow): string {
  switch (span) {
    case '10m':
      return 'últimos 10 min (Ao vivo)';
    case '1h':
      return '1 h';
    case '7d':
      return '7 dias';
    case '30d':
      return '30 dias';
    default:
      return '24 h';
  }
}

function pad2(n: number): string {
  return String(n).padStart(2, '0');
}

export function formatChartX(span: MonitoringWindow): (ts: number) => string {
  return (ts: number) => {
    const d = new Date(ts * 1000);
    if (span === '30d') {
      return `${pad2(d.getDate())}/${pad2(d.getMonth() + 1)}`;
    }
    if (span === '7d') {
      return `${pad2(d.getDate())}/${pad2(d.getMonth() + 1)} ${pad2(d.getHours())}h`;
    }
    return `${pad2(d.getHours())}:${pad2(d.getMinutes())}`;
  };
}

export function chartXSteps(span: MonitoringWindow): number[] {
  switch (span) {
    case '10m':
      return [60, 120, 300];
    case '1h':
      return [300, 600, 900];
    case '7d':
      return [21600, 43200, 86400];
    case '30d':
      return [86400 * 2, 86400 * 4, 86400 * 7];
    default:
      return [3600, 7200, 14400];
  }
}

export function formatPtNum(value: number, digits = 0): string {
  return value.toLocaleString('pt-BR', {
    minimumFractionDigits: digits,
    maximumFractionDigits: digits,
  });
}

export function formatMbps(value: number | null | undefined): string {
  if (value == null) return '—';
  if (value >= 1000) return `${formatPtNum(value / 1000, 2)} Gbps`;
  if (value >= 10) return `${formatPtNum(value, 0)} Mbps`;
  return `${formatPtNum(value, 1)} Mbps`;
}

export function formatSeriesValue(
  kind: MonitoringSeriesKind,
): (value: number | null | undefined) => string {
  switch (kind) {
    case 'cpu':
    case 'mem':
      return (v) => (v == null ? '—' : `${formatPtNum(v, 0)} %`);
    case 'temp':
      return (v) => (v == null ? '—' : `${formatPtNum(v, 0)} °C`);
    case 'volt':
      return (v) => (v == null ? '—' : `${formatPtNum(v, 1)} V`);
    case 'latency':
      return (v) => (v == null ? '—' : `${formatPtNum(v, v < 10 ? 1 : 0)} ms`);
    case 'traffic':
    case 'interface':
    case 'ap_traffic':
    case 'ap_capacity':
      return formatMbps;
    case 'ap_signal':
      return (v) => (v == null ? '—' : `${formatPtNum(v, 0)} dBm`);
    default:
      return (v) => (v == null ? '—' : formatPtNum(v, 0));
  }
}

export function seriesLabels(kind: MonitoringSeriesKind): [string, string?] {
  switch (kind) {
    case 'cpu':
    case 'mem':
    case 'temp':
      return ['Média', 'Máximo'];
    case 'volt':
      return ['Média', 'Mínimo'];
    case 'latency':
      return ['Latência média', 'Latência máxima'];
    case 'traffic':
    case 'interface':
    case 'ap_traffic':
      return ['Download', 'Upload'];
    case 'ap_signal':
      return ['Sinal médio', 'Ruído'];
    case 'ap_capacity':
      return ['Vazão', 'Capacidade estimada'];
    case 'sessions':
      return ['Sessões online'];
    default:
      return ['Online'];
  }
}

export function seriesThreshold(
  kind: MonitoringSeriesKind,
  linkSpeedMbps?: number,
  capEstMbps?: number,
): ChartThreshold | undefined {
  switch (kind) {
    case 'cpu':
      return { value: 90, label: 'Alerta: CPU acima de 90 % por 5 min' };
    case 'mem':
      return { value: 90, label: 'Alerta: memória acima de 90 %' };
    case 'temp':
      return { value: 70, label: 'Alerta: acima de 70 °C' };
    case 'volt':
      return { value: 22, label: 'Alerta: abaixo de 22 V' };
    case 'latency':
      return {
        value: 150,
        label: 'Alerta: média acima de 150 ms por 5 min',
        includeInScale: false,
      };
    case 'ap_capacity':
      if (capEstMbps && capEstMbps > 0) {
        return {
          value: capEstMbps * 0.8,
          label: 'Perto do limite: 80 % da capacidade',
        };
      }
      return undefined;
    case 'traffic':
    case 'interface':
    case 'ap_traffic':
      if (linkSpeedMbps && linkSpeedMbps > 0) {
        return {
          value: linkSpeedMbps,
          label: `Link: ${formatMbps(linkSpeedMbps)}`,
        };
      }
      return undefined;
    default:
      return undefined;
  }
}

export function formatActiveRangeText(range: ActiveChartRange): string {
  if (range.zoom) {
    const fmt = formatChartX(range.window);
    return `trecho ${fmt(range.zoom[0])}–${fmt(range.zoom[1])} · ${range.title}`;
  }
  return `${windowLabel(range.window)} · ${range.title}`;
}

export function buildChartSeries(
  kind: MonitoringSeriesKind,
  pts: MonitoringBucketPoint[],
) {
  const [labelA, labelB] = seriesLabels(kind);
  const s1 = pts.map((p) => (p.avg == null ? null : p.avg));
  const out: {
    label: string;
    token: '--chart-down' | '--chart-up';
    values: (number | null)[];
  }[] = [{ label: labelA, token: '--chart-down', values: s1 }];
  if (!labelB) return out;
  const dual =
    kind === 'traffic' ||
    kind === 'interface' ||
    kind === 'ap_traffic' ||
    kind === 'ap_signal' ||
    kind === 'ap_capacity';
  const s2 = pts.map((p) => {
    if (dual) return p.avg2 == null ? null : p.avg2;
    if (kind === 'volt') return p.min == null ? null : p.min;
    return p.max == null ? null : p.max;
  });
  out.push({ label: labelB, token: '--chart-up', values: s2 });
  return out;
}

export function formatGapCount(gaps: number): string {
  if (gaps === 0) return 'nenhuma';
  if (gaps === 1) return '1 lacuna';
  return `${gaps} lacunas`;
}
