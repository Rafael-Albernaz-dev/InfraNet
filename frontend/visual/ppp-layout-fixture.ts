import { configFixtureOperations } from './config-layout-fixture';
import { radioFixtureOperations } from './layout-radio-operations';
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

function buildWireframeSession(i: number, time: number) {
  const n = String(i + 1).padStart(4, '0');
  const conc = i < 60 ? 'CCR-CENTRO' : 'CCR-NORTE';
  const plan = PLANS[i % 3];
  const off = (i + 1) % 7 === 0;
  const blocked = i === 5 || i === 61;
  const diverge = i === 4 || blocked;
  const dl = +(2 + ((i * 7.3) % 95)).toFixed(1);
  const ul = +(0.3 + ((i * 1.7) % 18)).toFixed(1);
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
    state: off ? 'OFFLINE' : 'ONLINE',
    blocked,
    absent_end: off
      ? new Date(time - OFFLINE_MS[i % 4]).toISOString()
      : undefined,
    uptime: { min: upSec, max: upSec, known: true },
    duplicates: i === 9 ? 2 : 1,
    linked_device_name: CPES[i] || '',
    download: speed(dl),
    upload: speed(ul),
    context: {
      association: 'associated',
      profile: blocked ? 'Bloqueados' : plan[0],
      secret_state: 'active',
      vlan: 100,
      service: 'pppoe-0001',
      interface: 'ether1',
      profile_download_limit: blocked ? '1000000' : plan[1],
      profile_upload_limit: blocked ? '1000000' : plan[2],
      download_limit: diverge ? '1000000' : plan[1],
      upload_limit: diverge ? '1000000' : plan[2],
    },
  };
}

export function createWireframePPPSessions(time: number) {
  return Array.from({ length: 72 }, (_, i) => buildWireframeSession(i, time));
}

export function isRev9aScene(visualScene: string) {
  return (
    visualScene === 'ficha-ccr-centro-sesso-es' ||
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

export function resolveVisualLiveRows(
  visualScene: string,
  sessions: ReturnType<typeof resolveVisualSessions>,
) {
  if (isRev9aScene(visualScene)) {
    return sessions
      .filter((r) => r.state !== 'OFFLINE')
      .map((r) => ({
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
      reason: REASONS[idx % REASONS.length],
      row: s,
    }));
}

export function pppFixtureOperations(
  result: (data: object) => unknown,
  visualScene: string,
  time: number,
) {
  const wfSessions = createWireframePPPSessions(time);
  const rev9a = isRev9aScene(visualScene);
  const at = new Date(time - 12000).toISOString();
  const entries = rev9a
    ? wfSessions.slice(0, 50).map((s) => ({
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
      }))
    : [];
  const history = buildFixtureHistory(wfSessions, time);
  return {
    ListPPP: async () =>
      result({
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
    PPPoESessionHistory: async () =>
      result({
        history: rev9a ? history : [],
        total: rev9a ? history.length : 0,
        at: rev9a ? at : undefined,
      }),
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
