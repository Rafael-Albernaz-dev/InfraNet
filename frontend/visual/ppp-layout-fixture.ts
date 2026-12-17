import { configFixtureOperations } from './config-layout-fixture';
import { radioFixtureOperations } from './layout-radio-operations';
import type { PPRow } from '../src/platform/wails/pppoe-types';
import {
  sessions as baseSessions,
  liveSessionRows,
} from './layout-fixture-data';

const PLANS = [
  ['Plano 100M', '100000000', '20000000'],
  ['Plano 50M', '50000000', '10000000'],
  ['Plano 200M', '200000000', '40000000'],
] as const;

const OFFLINE_MS = [41 * 60e3, 3 * 86400e3, 26 * 86400e3, 2 * 3600e3];
const UPTIMES = [2 * 86400 + 3 * 3600, 5 * 3600 + 12 * 60, 11 * 86400];
const REASONS = [
  'Pedido do cliente',
  'Reinício do roteador',
  'Tempo de inatividade',
  'Perda de enlace',
];
const CPES: Record<number, string> = {
  0: 'CPE-0001',
  3: 'CPE-0002',
  7: 'CPE-0004',
  10: 'CPE-0005',
  11: 'CPE-0006',
  12: 'CPE-0007',
};

function buildSessionContext(
  plan: (typeof PLANS)[number],
  blocked: boolean,
  diverge: boolean,
  isAnchorClient: boolean,
) {
  const anchorOverrides = isAnchorClient
    ? {
        vlan: 1005,
        service: 'service14',
        interface: '<pppoe-cliente-0016>',
        delegated_prefix: '2001:db8:100::/56',
      }
    : {
        vlan: 100,
        service: 'pppoe-0001',
        interface: 'ether1',
        delegated_prefix: undefined,
      };
  return {
    association: 'associated',
    profile: blocked ? 'Bloqueados' : plan[0],
    secret_state: 'active',
    ...anchorOverrides,
    profile_download_limit: blocked ? '1000000' : plan[1],
    profile_upload_limit: blocked ? '1000000' : plan[2],
    download_limit: diverge ? '1000000' : plan[1],
    upload_limit: diverge ? '1000000' : plan[2],
  };
}

function buildWireframeSession(i: number, time: number) {
  const n = String(i + 1).padStart(4, '0');
  const conc = i < 60 ? 'CCR-CENTRO' : 'CCR-NORTE';
  const plan = PLANS[i % 3];
  const off = (i + 1) % 7 === 0;
  const blocked = i === 5 || i === 61;
  const diverge = i === 4 || blocked;
  const isAnchorClient = i === 15;
  const dl = isAnchorClient ? 16.5 : +(2 + ((i * 7.3) % 95)).toFixed(1);
  const ul = isAnchorClient ? 7.8 : +(0.3 + ((i * 1.7) % 18)).toFixed(1);
  const upSec = UPTIMES[i % 3] * 1e9;
  const speed = (v: number) =>
    off ? undefined : { min: v * 1e6, max: v * 1e6 };
  return {
    concentrator: conc,
    mtu: i % 5 === 3 ? 1480 : 1492,
    row_id: `row-${i}`,
    remote_id: `*${i}`,
    session_id: '81A' + n.slice(1),
    login: `cliente-${n}`,
    client: `Cliente ${n}`,
    address: `198.51.100.${10 + i}`,
    caller_id: `02:00:5E:00:${n.slice(0, 2)}:${n.slice(2)}`,
    encoding: isAnchorClient ? 'RADIUS' : undefined,
    state: off ? 'OFFLINE' : 'ONLINE',
    blocked,
    absent_end: off
      ? new Date(time - OFFLINE_MS[i % 4]).toISOString()
      : undefined,
    uptime: { min: upSec, max: upSec, known: true },
    duplicates: i === 9 ? 2 : 1,
    linked_device_name: CPES[i] || '',
    ...fixtureSessionSignal(i, n, time),
    download: speed(dl),
    upload: speed(ul),
    context: buildSessionContext(plan, blocked, diverge, isAnchorClient),
  };
}

function fixtureSessionSignal(i: number, n: string, time: number) {
  if (!CPES[i]) return {};
  const seed = [...`cliente-${n}`].reduce(
    (sum, char) => sum + char.charCodeAt(0),
    0,
  );
  const rx = -(54 + (seed % 17));
  return {
    ap_station: {
      ap_id: 'AP-NORTE',
      mac: `02:00:5E:00:${n.slice(0, 2)}:${n.slice(2)}`,
      interface: 'wlan1',
      bssid: '02:00:5E:00:10:01',
    },
    ap_signal: {
      rx,
      tx: seed % 5 === 0 ? undefined : rx + 3 + (seed % 4),
      seen: true,
      at: new Date(time - 12000).toISOString(),
    },
  };
}

export function createWireframePPPSessions(time: number) {
  return Array.from({ length: 72 }, (_, i) => buildWireframeSession(i, time));
}

export function isRev9aScene(visualScene: string) {
  return (
    visualScene === 'ficha-ccr-centro-sesso-es' ||
    visualScene === 'ficha-ap-norte-cliente-rev11' ||
    visualScene === 'sessao-enlace-rev11' ||
    visualScene.startsWith('ppp-')
  );
}

export function resolveVisualSessions(visualScene: string, time: number) {
  if (isRev9aScene(visualScene)) {
    const all = createWireframePPPSessions(time);
    return visualScene === 'ficha-ccr-centro-sesso-es'
      ? all.filter((s) => s.concentrator === 'CCR-CENTRO')
      : all;
  }
  if (!visualScene.includes('rev11')) return baseSessions;
  return baseSessions.map((row, index) =>
    index === 14
      ? {
          ...row,
          client: 'Cliente 0015',
          address: '198.51.100.24',
          download: { min: 21.4e6, max: 21.4e6 },
          upload: { min: 2.3e6, max: 2.3e6 },
        }
      : row,
  );
}

export function resolveVisualLiveRows(visualScene: string, sessions: PPRow[]) {
  if (isRev9aScene(visualScene)) {
    const active = sessions.filter((r) => r.state !== 'OFFLINE');
    const ordered =
      visualScene === 'ficha-ap-norte-cliente-rev11' ||
      visualScene === 'sessao-enlace-rev11'
        ? [
            ...active.filter((r) => r.row_id === 'row-15'),
            ...active.filter((r) => r.row_id !== 'row-15'),
          ]
        : active;
    return ordered.map((r) => ({
      kind: 'session',
      row_id: r.row_id,
      login: r.login,
      download: r.download,
      upload: r.upload,
    }));
  }
  const rows = liveSessionRows();
  if (visualScene !== 'sessao-enlace-rev11') return rows;
  return rows
    .filter((row) => row.row_id === 'row-14')
    .map((row) => ({
      ...row,
      download: { min: 9.2e6, max: 9.2e6 },
      upload: { min: 6.1e6, max: 6.1e6 },
    }));
}

function buildFixtureHistory(
  wfSessions: ReturnType<typeof createWireframePPPSessions>,
  time: number,
) {
  return wfSessions
    .filter((_, i) => i % 3 === 0)
    .map((s, idx) => ({
      id: idx + 1,
      kind: 'drop',
      device_id: s.concentrator,
      login: s.login,
      connected_at: new Date(time - (idx + 2) * 3600e3).toISOString(),
      disconnected_at: new Date(
        2026,
        10,
        18,
        16 - Math.floor(idx / 2),
        50 - ((idx * 13) % 50),
      ).toISOString(),
      outage_seconds: idx === 1 ? undefined : [180, 41, 7800, 720][idx % 4],
      still_out: idx === 1,
      reason:
        s.login === 'cliente-0016'
          ? 'Reinício do roteador'
          : REASONS[idx % REASONS.length],
      row: s,
    }));
}

function buildFixtureServers(at: string) {
  return [
    {
      id: 'srv-1',
      kind: 'server',
      device_id: 'CCR-CENTRO',
      concentrator: 'CCR-CENTRO',
      name: 'service14',
      service: 'service14',
      interface: 'vlan1005-p05',
      vlan: 1005,
      online: 17,
      registrations: 0,
      aps: ['AP-NORTE'],
      ap_devices: { 'AP-NORTE': 'AP-NORTE' },
      at,
    },
    {
      id: 'srv-2',
      kind: 'server',
      device_id: 'CCR-CENTRO',
      concentrator: 'CCR-CENTRO',
      name: 'service8',
      service: 'service8',
      interface: 'vlan1001-painel01',
      vlan: 1001,
      online: 17,
      registrations: 0,
      aps: [],
      at,
    },
    {
      id: 'srv-3',
      kind: 'server',
      device_id: 'CCR-CENTRO',
      concentrator: 'CCR-CENTRO',
      name: 'service1',
      service: 'service1',
      interface: 'ether7-switch-centro',
      online: 18,
      registrations: 0,
      aps: ['AP-NORTE', 'MikroTik (192.0.2.90)'],
      ap_devices: {
        'AP-NORTE': 'AP-NORTE',
        'MK-90': 'MikroTik (192.0.2.90)',
      },
      at,
    },
    {
      id: 'srv-4',
      kind: 'server',
      device_id: 'CCR-CENTRO',
      concentrator: 'CCR-CENTRO',
      name: 'service2',
      service: 'service2',
      interface: 'ether6-gerencia',
      invalid: true,
      online: 0,
      registrations: 0,
      aps: [],
      at,
    },
  ];
}

function buildFixtureDeviceLogs() {
  return [
    {
      device_id: 'CCR-CENTRO',
      device: 'CCR-CENTRO',
      at: '2026-11-18T19:52:00Z',
      last_at: '2026-11-18T19:52:00Z',
      category: 'ppp',
      severity: 'info',
      message: 'cliente-0016 logged in, 198.51.100.25',
      event: '',
      repeat: 1,
    },
    {
      device_id: 'CCR-CENTRO',
      device: 'CCR-CENTRO',
      at: '2026-11-18T19:50:00Z',
      last_at: '2026-11-18T19:50:00Z',
      category: 'ppp',
      severity: 'info',
      message: 'cliente-0016 logged out, Reinício do roteador',
      event: '',
      repeat: 1,
    },
    {
      device_id: 'CCR-CENTRO',
      device: 'CCR-CENTRO',
      at: '2026-11-18T01:14:00Z',
      last_at: '2026-11-18T01:14:00Z',
      category: 'ppp',
      severity: 'info',
      message: 'cliente-0016 logged in, 198.51.100.25',
      event: '',
      repeat: 1,
    },
  ];
}

function buildFixtureEntries(
  wfSessions: ReturnType<typeof createWireframePPPSessions>,
  at: string,
) {
  const entries = wfSessions.slice(0, 50).map((s) => ({
    id: s.row_id,
    kind: 'session',
    device_id: s.concentrator,
    concentrator: s.concentrator,
    name: s.login,
    observation_id: 'observation',
    client: s.client,
    profile: s.context.profile,
    state: s.state,
    blocked: s.blocked,
    online: s.state === 'ONLINE' ? 1 : 0,
    registrations: 0,
    at,
    session: s,
  }));
  if (
    new URLSearchParams(location.search).get('scene') === 'r1215-07-ppp-sessoes'
  ) {
    const entry = entries[1];
    Object.assign(entry, { client: '', profile: '' });
    Object.assign(entry.session, {
      client: '',
      context: undefined,
      catalog_missing: true,
    });
  }
  return entries;
}

function fixtureSignalResponse(
  result: (data: object) => unknown,
  wfSessions: ReturnType<typeof createWireframePPPSessions>,
  at: string,
) {
  return async (_p: string, _a: string, stations: { mac: string }[]) =>
    result({
      ap_station_signals: stations.map(
        (station) =>
          wfSessions.find((row) => row.ap_station?.mac === station.mac)
            ?.ap_signal ?? { seen: false, at },
      ),
    });
}

export function pppFixtureOperations(
  result: (data: object) => unknown,
  visualScene: string,
  time: number,
) {
  const wfSessions = createWireframePPPSessions(time);
  const rev9a = isRev9aScene(visualScene);
  const at = new Date(time - 12000).toISOString();
  const entries = rev9a ? buildFixtureEntries(wfSessions, at) : [];
  const history = buildFixtureHistory(wfSessions, time);
  const serverEntries = buildFixtureServers(at);
  return {
    GetAPStationSignals: fixtureSignalResponse(result, wfSessions, at),
    ListDeviceLog: async () =>
      result({
        rows: buildFixtureDeviceLogs(),
        total: 3,
        more: false,
        at: new Date(time - 60000).toISOString(),
      }),
    ListPPP: async (
      _p: string,
      _a: string,
      _d: string,
      q?: { screen?: string },
    ) =>
      q?.screen === 'servers'
        ? result({
            entries: serverEntries,
            total: serverEntries.length,
            next_cursor: '',
            catalog_dates: { 'CCR-CENTRO': at },
          })
        : result({
            entries,
            total: rev9a ? wfSessions.length : 0,
            next_cursor: rev9a ? '50' : '',
            counts: rev9a ? { ONLINE: 62, OFFLINE: 10, BLOCKED: 2 } : undefined,
            sources: rev9a
              ? [
                  {
                    device_id: 'CCR-CENTRO',
                    name: 'CCR-CENTRO',
                    read_at: at,
                    fresh: true,
                  },
                  {
                    device_id: 'CCR-NORTE',
                    name: 'CCR-NORTE',
                    read_at: at,
                    fresh: true,
                  },
                ]
              : undefined,
            options: rev9a
              ? {
                  state: ['ONLINE', 'OFFLINE', 'Bloqueado'],
                  concentrator: ['CCR-CENTRO', 'CCR-NORTE'],
                }
              : undefined,
            catalog_dates: { 'CCR-CENTRO': at },
          }),
    GetPPPSummary: async (_p: string, _a: string, device: string) =>
      result({
        total: 0,
        sources: [{ device_id: 'CCR-CENTRO' }],
        summary: {
          wallet: 0,
          online: device === 'CCR-CENTRO' ? 52 : 62,
          offline: device === 'CCR-CENTRO' ? 8 : 10,
          never_seen: 0,
          blocked: device === 'CCR-CENTRO' ? 1 : 2,
          drops_today: rev9a ? history.length : 0,
          plans: 0,
          servers: 0,
          invalid_servers: 0,
          falling_servers: 0,
          unlinked_servers: 0,
        },
      }),
    PPPoESessionHistory: async (
      _p: string,
      _a: string,
      _d: string,
      query?: { login?: string },
    ) => {
      const login = query?.login;
      const filtered = login
        ? history.filter((h) => h.login === login)
        : history;
      return result({
        history: rev9a ? filtered : [],
        total: rev9a ? filtered.length : 0,
        at: rev9a ? new Date(time - 60000).toISOString() : undefined,
      });
    },
  };
}

export function radioAndPPPFixtureOperations(
  result: (data: object) => unknown,
  reading: (id: string) => unknown,
  visualScene = '',
  time = Date.now(),
) {
  return {
    ...configFixtureOperations,
    ...radioFixtureOperations(result, reading),
    ...pppFixtureOperations(result, visualScene, time),
  };
}
