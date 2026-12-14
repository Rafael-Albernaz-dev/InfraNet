import type {
  MonitoringAPCapacityData,
  MonitoringAvailabilityData,
  MonitoringBucketPoint,
  MonitoringInterfacesData,
  MonitoringLogAnalysisData,
  MonitoringSeriesData,
  MonitoringSeriesInput,
  MonitoringSeriesKind,
} from '../src/platform/wails/monitoring';
import { rev1215MonitoringSeries } from './rev1215-monitoring-series';

const FIXED_NOW = 1765148400; // 2026-12-07T23:00:00Z

function makePoints(
  kind: MonitoringSeriesKind,
  stepSec: number,
): MonitoringBucketPoint[] {
  const pts: MonitoringBucketPoint[] = [];
  const count = 48;
  for (let i = count - 1; i >= 0; i--) {
    const at = FIXED_NOW - i * stepSec;
    if (i === 24 || i === 25) {
      pts.push({ at, samples: 0, gap: true });
      continue;
    }
    const wave = Math.sin(i / 6) * 0.5 + 0.5;
    if (kind === 'cpu') {
      const avg = 22 + wave * 28;
      pts.push({
        at,
        min: avg - 4,
        avg,
        max: Math.min(98, avg + 18),
        samples: 1,
      });
    } else if (kind === 'mem') {
      const avg = 42 + wave * 5;
      pts.push({ at, min: avg - 1, avg, max: avg + 2, samples: 1 });
    } else if (kind === 'temp') {
      const avg = 48 + wave * 9;
      pts.push({ at, min: avg - 1, avg, max: avg + 3, samples: 1 });
    } else if (kind === 'volt') {
      const avg = 24.1 - (i === 2 ? 2.1 : 0);
      pts.push({ at, min: avg - 0.2, avg, max: avg + 0.1, samples: 1 });
    } else if (kind === 'latency') {
      const avg = 1.8 + wave * 1.4;
      pts.push({ at, min: 1.2, avg, max: avg + 4, samples: 6 });
    } else if (kind === 'ap_signal') {
      pts.push({ at, min: -67, avg: -64, max: -61, avg2: -96, samples: 1 });
    } else if (kind === 'ap_capacity') {
      const tp = 45 + wave * 105;
      pts.push({
        at,
        min: tp - 8,
        avg: tp,
        max: tp + 10,
        avg2: 210,
        samples: 1,
      });
    } else if (
      kind === 'traffic' ||
      kind === 'interface' ||
      kind === 'ap_traffic'
    ) {
      const rx = 180 + wave * 240;
      const tx = 28 + wave * 34;
      pts.push({
        at,
        min: rx - 15,
        avg: rx,
        max: rx + 25,
        avg2: tx,
        samples: 1,
      });
    } else {
      const s = Math.round(118 + wave * 22);
      pts.push({ at, min: s - 2, avg: s, max: s + 2, samples: 1 });
    }
  }
  return pts;
}

function stepForWindow(window: string): number {
  if (window === '10m' || window === '1h') return 10;
  if (window === '7d') return 300;
  if (window === '30d') return 3600;
  return 60;
}

function linkSpeedForKind(kind: MonitoringSeriesKind): number {
  if (kind === 'traffic' || kind === 'interface') return 1000;
  if (kind === 'ap_traffic') return 300;
  return 0;
}

function buildSeries(input: MonitoringSeriesInput): MonitoringSeriesData {
  const kind = input.kind || 'sessions';
  const window = input.window || '24h';
  const stepSec = stepForWindow(window);
  const pts = makePoints(kind, stepSec);
  const last = pts[pts.length - 1];
  return {
    device_id: input.device_id,
    kind,
    window,
    step_sec: stepSec,
    interface:
      input.interface || (kind === 'traffic' ? 'sfp-sfpplus1' : undefined),
    link_speed_mbps: linkSpeedForKind(kind),
    points: pts,
    stats: {
      now: last.avg,
      avg: last.avg,
      p95: last.max ?? last.avg,
      max: last.max ?? last.avg,
      min: last.min ?? last.avg,
      gaps: 1,
      now2: last.avg2,
    },
    markers: [
      {
        at: FIXED_NOW - 2 * stepSec,
        kind: 'POWER_REBOOT',
        label: 'Reinício',
        detail: 'Reinício · energia (tensão caiu para 21,8 V)',
      },
      {
        at: FIXED_NOW - 14 * stepSec,
        kind: 'CONFIG_CHANGE',
        label: 'Configuração',
        detail: 'Mudança de configuração · /queue simple',
      },
    ],
    supported: true,
  };
}

function buildInterfaces(deviceId: string): MonitoringInterfacesData {
  return {
    device_id: deviceId,
    uplink: 'sfp-sfpplus1',
    supported: true,
    interfaces: [
      {
        name: 'sfp-sfpplus1',
        kind: 'ether',
        is_uplink: true,
        running: true,
        speed_mbps: 1000,
        rx_now_mbps: 412,
        tx_now_mbps: 58,
        rx_avg_24h_mbps: 380,
        tx_avg_24h_mbps: 52,
        peak_24h_mbps: 912,
        peak_usage_pct: 91,
        errors_24h: 0,
      },
      {
        name: 'ether7-switch-centro',
        kind: 'ether',
        is_uplink: false,
        running: true,
        speed_mbps: 1000,
        rx_now_mbps: 170,
        tx_now_mbps: 22,
        rx_avg_24h_mbps: 160,
        tx_avg_24h_mbps: 20,
        peak_24h_mbps: 402,
        peak_usage_pct: 40,
        errors_24h: 1204,
      },
      {
        name: 'vlan1005-p05',
        kind: 'vlan',
        is_uplink: false,
        running: true,
        rx_now_mbps: 91,
        tx_now_mbps: 12,
        rx_avg_24h_mbps: 88,
        tx_avg_24h_mbps: 11,
        peak_24h_mbps: 190,
        errors_24h: 0,
      },
    ],
  };
}

function buildAvailability(deviceId: string): MonitoringAvailabilityData {
  return {
    device_id: deviceId,
    uptime_7d_pct: 99.93,
    uptime_30d_pct: 99.71,
    loss_24h_pct: 0,
  };
}

function buildAPCapacity(deviceId: string): MonitoringAPCapacityData {
  return {
    device_id: deviceId,
    throughput_now_mbps: 118,
    throughput_p95_mbps: 148,
    capacity_est_mbps: 210,
    peak_usage_pct: 70,
    airtime_pct: 64,
    clients_now: 18,
    headroom_clients: 2,
    channel_width_mhz: 20,
    efficiency: 0.62,
    supported: true,
    clients: [
      {
        login: 'cliente-0016',
        mac: '00:11:22:33:44:16',
        interface: 'wlan1',
        signal_dbm: -78,
        ccq_pct: 71,
        tx_mod_mbps: 24,
        rx_mod_mbps: 36,
        peak_24h_mbps: 11,
        airtime_pct: 19,
        online: true,
      },
      {
        login: 'cliente-0001',
        mac: '00:11:22:33:44:01',
        interface: 'wlan1',
        signal_dbm: -61,
        ccq_pct: 94,
        tx_mod_mbps: 117,
        rx_mod_mbps: 130,
        peak_24h_mbps: 22,
        airtime_pct: 8,
        online: true,
      },
    ],
  };
}

function buildLogAnalysis(
  deviceId: string,
  period: '24h' | '7d' | '30d',
): MonitoringLogAnalysisData {
  const isAP = deviceId.toUpperCase().includes('AP');
  const firstKey = isAP ? 'radio' : 'ppp';
  const firstLabel = isAP ? 'Rádio (desconexão de CPE)' : 'PPP';
  const bars = Array.from({ length: 24 }, (_, i) => ({
    at: FIXED_NOW - (23 - i) * 3600,
    label: `${String((i + 7) % 24).padStart(2, '0')}h`,
    counts: {
      [firstKey]: 10 + (i % 5),
      security: i === 16 ? 19 : 2,
      power: i === 22 ? 4 : 0,
      config: 1,
    },
    total: 13 + (i % 5) + (i === 16 ? 17 : 0),
  }));
  return {
    device_id: deviceId,
    period: period || '24h',
    categories: [
      { key: firstKey, label: firstLabel, token: '--chart-down', total: 288 },
      {
        key: 'security',
        label: 'Segurança e acesso',
        token: '--chart-alerta',
        total: 65,
      },
      {
        key: 'power',
        label: 'Energia e reinício',
        token: '--chart-up',
        total: 4,
      },
      {
        key: 'config',
        label: 'Configuração e integração',
        token: '--g99',
        total: 24,
      },
    ],
    bars,
    peaks: [
      {
        when: '23:00–00:00',
        from_unix: FIXED_NOW - 3600,
        to_unix: FIXED_NOW,
        category: 'security',
        cat_label: 'Segurança e acesso',
        count: 19,
        normal_avg: 3,
        top_sample: 'login failure for user admin from 192.0.2.77 via ssh',
      },
    ],
    recurrences: [
      {
        pattern: isAP
          ? 'cliente-0016 disconnected, signal strength -78'
          : 'cliente-0007 terminating… peer is not responding',
        category: firstKey,
        cat_label: firstLabel,
        count: 37,
        first_at: '2026-12-01T08:02:00Z',
        last_at: '2026-12-07T23:51:00Z',
      },
    ],
    login_failures: [
      {
        source: '192.0.2.77',
        user: 'admin',
        via: 'SSH',
        count_24h: 19,
        last_at: '2026-12-07T23:58:00Z',
      },
    ],
    cpe_disconnects: isAP
      ? [
          {
            reason: 'sinal fraco (signal strength)',
            count_24h: 37,
            cpe_count: 4,
            worst_cpe: 'cliente-0016',
            filter_key: 'signal strength',
          },
        ]
      : undefined,
  };
}

export function monitoringFixtureOperations(scene?: string) {
  const wrap = <T>(profile: string, activation: string, data: T) => ({
    code: 'OK',
    profile_id: profile,
    activation_id: activation,
    data,
  });
  return {
    MonitoringSeries: async (
      p: string,
      a: string,
      input: MonitoringSeriesInput,
    ) =>
      wrap(p, a, rev1215MonitoringSeries(scene, input) ?? buildSeries(input)),
    MonitoringInterfaces: async (p: string, a: string, deviceId: string) =>
      wrap(p, a, buildInterfaces(deviceId)),
    MonitoringAvailability: async (p: string, a: string, deviceId: string) =>
      wrap(p, a, buildAvailability(deviceId)),
    MonitoringAPCapacity: async (p: string, a: string, deviceId: string) =>
      wrap(p, a, buildAPCapacity(deviceId)),
    MonitoringLogAnalysis: async (
      p: string,
      a: string,
      deviceId: string,
      period: '24h' | '7d' | '30d',
    ) => wrap(p, a, buildLogAnalysis(deviceId, period)),
  };
}
