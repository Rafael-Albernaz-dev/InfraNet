import type { Device } from '../src/features/equipment/equipment-api';
import { RadioRoles } from '../src/features/equipment/radio-contract';
import type { EventRow, EventsQueryInput } from '../src/platform/wails/events';
import type {
  MonitoringSeriesData,
  MonitoringSeriesInput,
} from '../src/platform/wails/monitoring';
import { rememberPoolSample } from '../src/features/pppoe/pppoe-pool-samples';
import { rev1215Inventory } from './rev1215-inventory';
import { monitoringFixtureOperations } from './monitoring-layout-fixture';
import series from './rev1215-overview-series.json';

export const overviewNow = Date.parse('2026-11-19T17:21:00Z');

const cpeIssue: Record<number, [number, number]> = {
  9: [14, 259_200],
  12: [21, 32_400],
  15: [28, 2460],
  18: [35, 7200],
};

export function overviewInventory() {
  const devices = rev1215Inventory(overviewNow);
  const at = new Date(overviewNow).toISOString();
  const cpe = devices.find((device) => device.id === 'CPE-0001')!;
  for (let i = 8; i < 48; i++) {
    const id = `CPE-${String(i).padStart(4, '0')}`;
    const issue = cpeIssue[i];
    const since = issue
      ? new Date(overviewNow - issue[1] * 1000).toISOString()
      : at;
    devices.push({
      ...cpe,
      id,
      name: id,
      address: `198.51.100.${i + 20}`,
      revision: 1,
      pulse: { state: issue ? 'OFFLINE' : 'ONLINE', since, checked_at: at },
      cpe_login: issue
        ? { login: `cliente-${String(issue[0]).padStart(4, '0')}` }
        : undefined,
    } as Device);
  }
  return devices.map((device) => {
    if (device.id === 'ENERGIA-NORTE') return { ...device, active: true };
    if (device.role !== RadioRoles.ap || !device.result) return device;
    return {
      ...device,
      maintenance: undefined,
      radio_summary: {
        observed_at: device.result.observed_at,
        clients: device.id === 'AP-NORTE' ? 18 : undefined,
      },
    };
  });
}

export function overviewLink(id: string) {
  if (id === 'CPE-0012') return { ap_id: 'AP-SUL' };
  if (['CPE-0009', 'CPE-0015', 'CPE-0018'].includes(id))
    return { ap_id: 'AP-NORTE' };
}

export function seedOverviewPoolReading() {
  const ended_at = new Date(overviewNow - 1000).toISOString();
  rememberPoolSample(
    {
      profile: 'visual',
      activation: 'fixture',
      deviceId: 'CCR-CENTRO',
      revision: 1,
    },
    {
      scope: 'conc-pools',
      started_at: ended_at,
      ended_at,
      duration_ns: 0,
      rows: [
        {
          kind: 'ipv4-pools',
          uptime: { min: 0, max: 0, known: false },
          concentrator: { fields: { name: 'pool-cgnat', size: '1000' } },
        },
        {
          kind: 'ipv4-used',
          uptime: { min: 0, max: 0, known: false },
          concentrator: { fields: { name: 'pool-cgnat', count: '980' } },
        },
      ],
    },
  );
}

const eventSeed = [
  ['14:20', '', 'EDGE_NO_RESPONSE', 'BORDA-0001', 'critical', 240],
  ['14:05', 'AP-NORTE', 'BURST', 'AP-NORTE', 'critical', 360],
  ['13:47', 'CCR-CENTRO', 'CLIENT_FLAPPING', 'cliente-0007', 'medium', 0],
  ['13:52', 'AP-NORTE', 'LIVE_READ_FAILED', 'AP-NORTE', 'medium', 0],
  ['13:40', 'AP-NORTE', 'AP_CLIENTS_LOST', 'wlan1', 'critical', 360],
  ['11:15', 'CCR-CENTRO', 'PORT_SPEED', 'ether7-switch-centro', 'medium', 0],
  ['08:05', '', 'NO_NETWORK', '', 'critical', 360],
] as const;

function overviewEvents(query: EventsQueryInput) {
  const rows = eventSeed
    .map(
      ([clock, device, kind, subject, severity, length], index): EventRow => {
        const started_at = new Date(
          `2026-11-19T${clock}:00-03:00`,
        ).toISOString();
        const ended_at = length
          ? new Date(Date.parse(started_at) + length * 1000).toISOString()
          : '';
        return {
          event_id: `overview-${index}`,
          device_id: device,
          device,
          kind,
          subject,
          severity,
          started_at,
          ended_at,
          state: length ? 'closed' : 'open',
          before: '',
          after: '',
          reason: '',
          source: 'collector',
        };
      },
    )
    .filter(
      (event) =>
        (!query.priority ||
          (event.severity && query.priority.includes(event.severity))) &&
        (!query.open_only || event.state === 'open'),
    );
  const start = query.offset || 0;
  return {
    rows: rows.slice(start, start + (query.limit || rows.length)),
    total: rows.length,
  };
}

const sessionsShare: Record<string, number> = {
  'CCR-CENTRO': 0.8,
  'CCR-NORTE': 0.2,
};

function overviewSeries(
  input: MonitoringSeriesInput,
): MonitoringSeriesData | undefined {
  const { kind, window, device_id } = input;
  if (window !== '24h' || (kind !== 'sessions' && kind !== 'traffic')) return;
  const sample = series[kind];
  const [primary, secondary] = sample.values;
  const count = kind === 'sessions' ? (sessionsShare[device_id] ?? 0) : 1;
  return {
    device_id,
    window,
    kind,
    step_sec: sample.step,
    interface: kind === 'traffic' ? 'sfp-sfpplus1' : undefined,
    supported: true,
    markers: [],
    points: primary.map((value, i) => ({
      at: sample.start + i * sample.step,
      avg: value == null ? undefined : value * count,
      avg2: secondary?.[i] ?? undefined,
      samples: value == null ? 0 : 1,
    })),
    stats:
      kind === 'traffic'
        ? {
            now: 412,
            now2: 58,
            avg: 305,
            max: 622,
            p95: 449,
            avg2: 34,
            max2: 57,
            p952: 51,
            gaps: 1,
          }
        : { now: 78 * count, gaps: 1 },
  };
}

export function overviewOperations(result: (data: object) => unknown) {
  return {
    ListEvents: async (_p: string, _a: string, query: EventsQueryInput) =>
      result(overviewEvents(query)),
    MonitoringSeries: async (
      p: string,
      a: string,
      input: MonitoringSeriesInput,
    ) => {
      const snapshot = overviewSeries(input);
      return snapshot
        ? result(snapshot)
        : monitoringFixtureOperations().MonitoringSeries(p, a, input);
    },
  };
}
