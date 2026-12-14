import * as rev1215 from './rev1215-layout-data';
import { rev1215ConcentratorRows } from './rev1215-concentrator';
import { layoutFixtureInventory } from './layout-fixture-inventory';
import {
  overviewOperations,
  overviewLink,
  overviewNow,
  seedOverviewPoolReading,
} from './rev1215-overview-fixture';
import {
  isRev9aScene,
  radioAndPPPFixtureOperations,
  resolveVisualLiveRows,
  resolveVisualSessions,
} from './ppp-layout-fixture';
import {
  base5Scenes,
  curve,
  layoutWave as wave,
  layoutFixtureResult as result,
} from './layout-fixture-data';
import {
  prepareCredentialScene,
  credentialSceneReady,
  visualCredentials,
} from './layout-credential';
export { credentialSceneReady };
import { sessionLinkFixture } from './session-link-fixture';
import { createRadioLayoutReading } from './radio-layout-reading';
import { importFixtureOperations } from './inventory-import-layout-fixture';
import { trashedFixtureDevices } from './workspace-fixture-data';
import { monitoringFixtureOperations } from './monitoring-layout-fixture';
import { createBase5List, prepareBase5Scene } from './inventory-layout-fixture';
import {
  collectorEvents,
  collectorFixtureOperations,
} from './collector-layout-data';
import { pulsePolicyFixtureOperations } from './pulse-policy-layout-data';
import { aiDiagFixtureOperations } from './ai-diag-layout-data';
import { concentratorLayoutRead } from './concentrator-layout-fixture';
import savedReadings from './layout-readings.json';
import {
  RadioRoles,
  RadioModes,
  RadioTransports,
  RadioFamilies,
} from '../src/features/equipment/radio-contract';
import type { Device } from '../src/features/equipment/equipment-api'; // Fixtures use documentation addresses, not production data.
const params = new URLSearchParams(location.search);
const requestedScene = params.get('scene') || '';
const visualScene = params.get('fixtureScene') || params.get('scene') || '';
const apScene = visualScene.startsWith('ficha-ap-norte');
const isBase5Scene = base5Scenes.has(visualScene);
const time =
  visualScene === 'visao'
    ? overviewNow
    : Date.parse(rev1215.fixtureClock(requestedScene, visualScene));
const isRev9aPPP = isRev9aScene(visualScene);
const sessions = resolveVisualSessions(visualScene, time).map((row) =>
  rev1215.fixtureSession(row, requestedScene),
);
const entries = [
  ['CCR-CENTRO', 'concentrator', '192.0.2.1', '6.49', '12d4h', 8, 12],
  ...(visualScene.startsWith('ppp-')
    ? [['CCR-NORTE', 'concentrator', '192.0.2.2', '6.49', '9d1h', 6, 12]]
    : []),
  ['AP-NORTE', RadioRoles.ap, '192.0.2.20', '6.48', '30d1h', 14, 240],
  ['CPE-0001', RadioRoles.cpe, '192.0.2.101', '6.47', '3d7h', 5, 120],
  ['PTP-0001', RadioRoles.ptp, '192.0.2.50', '6.49', '45d2h', 3, 3600],
  ['AP-SUL', RadioRoles.ap, '192.0.2.21', '6.48', '', undefined, 86400 * 9],
  ['EQP-0001', 'other', '192.0.2.80', '', '', undefined, 0],
];
const baseDevices = entries.map(
  ([name, role, address, version, uptime, cpu, age]) => ({
    id: name,
    name,
    role,
    address,
    port: 22,
    transport: RadioTransports.ssh,
    credential_id:
      name === 'CCR-CENTRO'
        ? 'concentrator'
        : name === 'PTP-0001'
          ? RadioRoles.ptp
          : 'radio',
    revision: 1,
    active: name !== 'AP-SUL',
    fingerprint: name === 'EQP-0001' ? '' : 'SHA256:xxxx…xxxx',
    trust_origin: 'first-connection',
    result: version
      ? {
          identity: name === 'CCR-CENTRO' ? name : 'id-genérico',
          family: 'v6',
          board: 'Modelo-X',
          version: `RouterOS ${version}`,
          uptime,
          cpu_percent: cpu,
          free_memory_bytes: 59 * 1024 ** 3,
          total_memory_bytes: 100 * 1024 ** 3,
          observed_at: new Date(time - Number(age) * 1000).toISOString(),
          source: 'SSH',
          quality: 'complete',
          interface_part: {
            status: 'complete',
            observed_at: new Date(time - 360000).toISOString(),
            counts_known: true,
            eligible: 2,
            dynamic: 23,
            total: 25,
            source: 'SSH',
            code: 'OK',
          },
          interfaces: [
            { name: 'ether1', kind: 'ether', running: true, disabled: false },
            { name: 'ether2', kind: 'ether', running: false, disabled: false },
          ],
        }
      : undefined,
  }),
) as Device[];
const rev1215InventoryScene = /^r1215-0[23]-/.test(requestedScene);
const rev1215ConcentratorScene = /^r1215-0[89]-/.test(requestedScene);
const devices = layoutFixtureInventory(
  baseDevices,
  visualScene,
  requestedScene,
  time,
);
const credentials = visualCredentials(visualScene);
const sessionCpeLink = (id: string) =>
  id === 'CPE-0001' ? sessionLinkFixture(time) : undefined;
const current = {
  observation_id: 'observation',
  count: sessions.length,
  online: isRev9aPPP ? 52 : 22,
  offline: isRev9aPPP ? 8 : 3,
  provenance: { ended_at: new Date(time - 12000).toISOString() },
  quality: { status: 'complete' },
};
const radioReading = createRadioLayoutReading(
  devices,
  time,
  visualScene,
  requestedScene,
);
function read(scope: string, deviceId?: string) {
  const at = new Date(
    time - (rev1215ConcentratorScene ? 12_000 : 360_000),
  ).toISOString();
  const extra = savedReadings as Record<string, object[]>;
  const scopeRows =
    (rev1215ConcentratorScene && rev1215ConcentratorRows(scope)) ||
    (scope === 'ap-access-list' ? rev1215.accessListFixture() : undefined) ||
    (scope === RadioModes.live
      ? resolveVisualLiveRows(visualScene, sessions)
      : extra[scope]) ||
    (scope === 'traffic'
      ? [
          {
            kind: 'traffic',
            row_id: 'row-0',
            login: 'cliente-0001',
            traffic: {
              points: Array.from({ length: 30 }, (_, i) => ({
                t: i * 2000,
                gap: i === 16 || i === 17,
                d: wave(i, 11, 6) * 1e6,
                u: wave(i + 4, 1.1, 0.45) * 1e6,
              })),
              download_bytes: '432013312',
              upload_bytes: '38797312',
              covered_ns: 54e9,
              gaps: 1,
              average_download: { min: 98e5, max: 98e5 },
              average_upload: { min: 9e5, max: 9e5 },
              peak_download: { min: 182e5, max: 182e5 },
              peak_upload: { min: 16e5, max: 16e5 },
            },
          },
        ]
      : scope === 'series'
        ? curve
            .map((online, i) => ({
              kind: 'point',
              point: {
                at: new Date(
                  (1793800000 - 86400 + i * 3600) * 1000,
                ).toISOString(),
                resolution: 3600,
                online: online ?? undefined,
                online_min: online ?? undefined,
                online_max: online ?? undefined,
                samples: 1,
                gap: online == null,
                drop: i === 15,
              },
            }))
            .reverse()
        : []);
  const rows = rev1215.fixtureEquipmentRows(
    requestedScene,
    deviceId,
    scope,
    scopeRows,
  );
  return {
    scope,
    rows,
    started_at: new Date(time - 60000).toISOString(),
    ended_at: rev1215.fixtureReadEndAt(scope, time, at),
    pools_available: true,
    uplinks_available: true,
    pool_total: 1,
    uplink_total: 1,
    availability: {
      services: 'complete',
      packages: 'complete',
      interfaces: 'complete',
      pools: 'complete',
      auth: 'complete',
      fasttrack: 'complete',
      ports: 'complete',
    },
    duration_ns: 60e9,
  };
}
function pppoeSessionFixtureOps(result: (data: object) => unknown) {
  return {
    GetPPPoECurrent: async () => result({ current }),
    ListPPPoESessions: async (
      _p: string,
      _a: string,
      _d: string,
      _o: string,
      q: { search: string; page_size?: number },
      cursor: string,
    ) => {
      const rows =
        visualScene === 'sessao-enlace-rev11'
          ? [sessions[14], ...sessions.filter((_, i) => i !== 14)]
          : sessions;
      const filtered = rows.filter(
        (row) => !q.search || row.login.includes(q.search),
      );
      const limit = isRev9aPPP ? q.page_size || 50 : 10;
      const start = Number(cursor) || 0;
      return result({
        rows: filtered.slice(start, start + limit),
        total: filtered.length,
        next_cursor:
          start + limit < filtered.length ? String(start + limit) : '',
      });
    },
    GetPPPoESession: async (
      _p: string,
      _a: string,
      _d: string,
      _o: string,
      id: string,
    ) => result({ rows: sessions.filter((row) => row.row_id === id) }),
  };
}
export function installFixture() {
  Date.now = () => time;
  if (visualScene === 'visao') seedOverviewPoolReading();
  const listInventory = createBase5List(devices, result);
  let savedColumns: string[] =
    visualScene === 'equipamentos-colunas'
      ? [
          'equipment',
          'role',
          'status',
          'block',
          'model',
          'address',
          'online',
          'offline',
          'uptime',
          'cpu',
          'last_reading',
          'memory',
          'voltage',
        ]
      : [];
  Object.assign(window, {
    go: {
      presentation: {
        App: {
          ...radioAndPPPFixtureOperations(
            result,
            radioReading,
            visualScene,
            time,
          ),
          ...importFixtureOperations(visualScene, result),
          ...collectorFixtureOperations,
          ...pulsePolicyFixtureOperations(result, time),
          Status: async () => ({ code: 'OK', columns: savedColumns }),
          SetInventoryColumns: async (columns: string[]) => {
            savedColumns = columns;
            return { code: 'OK', columns };
          },
          ListEquipmentFiltered: async (
            _p: string,
            _a: string,
            f: {
              search: string;
              cursor: number;
              inactive: boolean;
              role: string;
              block: string;
              block_empty: boolean;
              model: string;
            },
          ) =>
            listInventory(
              f.search,
              f.cursor,
              f.inactive || rev1215InventoryScene,
              f.role,
              f.block,
              f.block_empty,
              f.model,
            ),
          ListEquipment: async (
            _p: string,
            _a: string,
            search: string,
            _cursor: number,
            inactive: boolean,
          ) =>
            isBase5Scene || rev1215InventoryScene
              ? listInventory(
                  search,
                  _cursor,
                  rev1215InventoryScene && !inactive,
                  '',
                  '',
                  false,
                  '',
                  inactive,
                )
              : result({
                  devices: devices.filter(
                    (d) => (inactive || d.active) && d.name.includes(search),
                  ),
                  total_devices: devices.length,
                }),
          GetEquipment: async (_p: string, _a: string, id: string) =>
            result({ device: devices.find((d) => d.id === id) }),
          ListTrashedEquipment: async () =>
            result({
              trashed_count: trashedFixtureDevices.length,
              devices: trashedFixtureDevices.map((d) => ({
                ...d,
                transport: RadioTransports.ssh,
              })),
            }),
          EquipmentCounters: async () =>
            result({
              trashed_count: trashedFixtureDevices.length,
              pulse_network: 'ok',
            }),
          ListCredentials: async () =>
            result({
              credentials,
              credential_defaults: {
                ap: 'radio',
                cpe: 'radio',
                [RadioRoles.ptp]: RadioRoles.ptp,
              },
            }),
          ...pppoeSessionFixtureOps(result),
          ListPPPoEReferences: async () =>
            result({
              references: [
                {
                  reference_id: 'reference',
                  observation_id: 'old',
                  created_at: '2026-11-02T17:00:00Z',
                  count: 23,
                },
              ],
              total: 1,
            }),
          ComparePPPoE: async () =>
            result({
              deltas: [
                ...[1, 4].map((i) => ({
                  category: 'changed',
                  base: sessions[i],
                  target: sessions[i],
                  base_row: sessions[i].row_id,
                  target_row: sessions[i].row_id,
                  address_changed: i === 1,
                  caller_changed: i === 4,
                })),
                ...[
                  [8, 'ambiguous'],
                  [19, 'new'],
                  [29, 'absent'],
                ].map(([i, category]) => ({
                  category,
                  target: {
                    ...sessions[0],
                    login: `cliente-${String(Number(i) + 1).padStart(4, '0')}`,
                  },
                })),
              ],
              total: 5,
            }),
          GetRadioLink: async (
            _p: string,
            _a: string,
            _d: string,
            _o: string,
            row: string,
          ) =>
            result({
              link: row === 'row-0' ? sessionLinkFixture(time) : undefined,
            }),
          PPPoEContextCounts: async () =>
            result({
              groups: [
                { service: 'pppoe-0001', vlan: 100, count: 23, peak_7d: 25 },
              ],
              total: 1,
            }),
          GetDeviceMonitoring: async (
            _p: string,
            _a: string,
            deviceId: string,
            scope: string,
          ) =>
            result({
              read: read(scope, deviceId),
              total: scope === 'series' ? curve.length : 0,
              next_cursor: '',
            }),
          GetRadio: async (_p: string, _a: string, d: string) =>
            result({
              reading: radioReading(d),
              link:
                visualScene === 'visao' ? overviewLink(d) : sessionCpeLink(d),
              interface_aps:
                apScene && d === 'AP-NORTE'
                  ? [
                      {
                        concentrator_id: 'CCR-CENTRO',
                        interface: 'vlan1004',
                        ap_ids: ['AP-NORTE'],
                      },
                    ]
                  : undefined,
              total: apScene ? 9 : 2,
              more: false,
              next_offset: 0,
              profile: {
                device_id: d,
                family: RadioFamilies.routerOSWirelessV6,
                confirmed: true,
                warning: 24,
                critical: visualScene === 'visao' && d === 'AP-NORTE' ? 20 : 32,
              },
            }),
          GetPPPoEDiagnostic: async (
            _p: string,
            _a: string,
            _d: string,
            scope: string,
          ) =>
            result({
              diagnostic: {
                diagnostic_id: scope,
                device_id: 'CCR-CENTRO',
                scope,
                count: scope === 'radius' ? 2 : 3,
                provenance: {
                  ended_at: new Date(time - 1200000).toISOString(),
                  version: '6.49',
                },
                quality: { status: 'complete' },
              },
              total: 1,
            }),
          ListPPPoEDiagnostic: async (
            _p: string,
            _a: string,
            _d: string,
            scope: string,
          ) =>
            result({
              diagnostic_rows:
                scope === 'radius'
                  ? [
                      {
                        id: 'aaa',
                        kind: 'aaa',
                        use_radius: true,
                        accounting: true,
                      },
                      {
                        id: 'radius',
                        kind: 'radius',
                        address: '192.0.2.10',
                        services: 'ppp',
                        auth_port: 1812,
                        accounting_port: 1813,
                        disabled: false,
                        protocol: 'udp',
                        counters: {
                          pending: '0',
                          requests: '0',
                          accepts: '0',
                          rejects: '0',
                          resends: '0',
                          timeouts: '0',
                          bad_replies: '0',
                          last_rtt: { known: true, min: 4e6, max: 4e6 },
                        },
                      },
                    ]
                  : [
                      {
                        id: 'service',
                        kind: 'service',
                        name: 'pppoe-0001',
                        parent: 'ether1',
                        range: '',
                        disabled: false,
                        relation: 'resolved',
                      },
                      {
                        id: 'vlan',
                        kind: 'vlan',
                        name: 'vlan100',
                        parent: 'ether1',
                        vlan_id: 100,
                        disabled: false,
                      },
                      {
                        id: 'absent',
                        kind: 'ether',
                        name: 'pppoe-out7',
                        not_seen_since: '2026-11-04T10:12:00Z',
                      },
                    ],
              total: 1,
            }),
          StartPPPoERead: async (
            _p: string,
            _a: string,
            _d: string,
            _op: string,
            scope: string,
          ) => result({ job: { id: scope, state: 'RUNNING', code: 'OK' } }),
          PPPoEReadStatus: async (_p: string, _a: string, job: string) =>
            result({
              read: rev1215ConcentratorScene
                ? read(job)
                : concentratorLayoutRead(job) || read(job),
              job: {
                id: job,
                state: job === 'traffic' ? 'RUNNING' : 'SUCCEEDED',
                code: 'OK',
              },
              total: 1,
            }),
          StopPPPoETraffic: async () =>
            result({
              read: read('traffic'),
              job: { id: 'traffic', state: 'CANCELLED', code: 'CANCELLED' },
              total: 1,
            }),
          CancelPPPoEReadOperation: async () => result(),
          CancelPPPoERead: async () => result(),
          ListEvents: async () => result(collectorEvents(visualScene, time)),
          ...aiDiagFixtureOperations(visualScene),
          ...monitoringFixtureOperations(requestedScene),
          ...rev1215.fixtureOperations(
            requestedScene,
            time,
            result,
            sessions[0],
          ),
          ...(visualScene === 'visao' && overviewOperations(result)),
        },
      },
    },
  });
  prepareBase5Scene(visualScene, document);
  prepareCredentialScene(visualScene);
}
