import {
  localTableKey,
  saveLocalTable,
} from '../src/shared/ui/local-table-storage';
import type { LogRow } from '../src/platform/wails/device-log';
import {
  RadioCodes,
  RadioRoles,
} from '../src/features/equipment/radio-contract';
import { collectorEvents } from './collector-layout-data';
import type { Device } from '../src/features/equipment/equipment-api';
import { sessionAccount } from '../src/shared/testing/session-account-fixture';

type InventoryResult = { data: { devices: Device[]; total_devices: number } };
type LogRead = (
  ...args: unknown[]
) => Promise<{ data: { rows: LogRow[]; total: number } }>;
type InventoryRead = (...args: unknown[]) => Promise<InventoryResult>;

function showSampleDevices(source: Device) {
  const checkedAt = new Date(Date.now()).toISOString();
  const extras: [string, Partial<Device>][] = [
    ['AP-INATIVO', { active: false }],
    [
      'AP-MANUTENÇÃO',
      {
        active: true,
        maintenance: {
          until: new Date(Date.now() + 3600_000).toISOString(),
          reason: 'Manutenção programada',
        },
      },
    ],
    [
      'AP-SEM-ACESSO',
      {
        active: true,
        pulse: {
          state: 'ONLINE',
          checked_at: checkedAt,
          since: checkedAt,
          last_reply: checkedAt,
        },
        access_failure: { code: RadioCodes.REMOTE_AUTH_FAILED },
      },
    ],
  ];
  return extras.map(([name, flags], i) => ({
    ...source,
    id: name,
    name,
    role: RadioRoles.ap,
    address: `192.0.2.${230 + i}`,
    ...flags,
  }));
}

function menuInventory(result: InventoryResult, scenario: string) {
  const benchmark = scenario === 'ws-group-benchmark';
  const names = benchmark
    ? Array.from({ length: 15 }, (_, i) => `Grupo ${i + 1}`)
    : ['Região Centro', 'Região Norte', 'Região Sul'];
  const groups = names.map((name, i) => ({
    id: `group-${i}`,
    parent_id: '',
    name,
  }));
  const listed = result.data.devices;
  if (!listed.length) return result;
  const hasShowSamples = /^r1210-(1[4-9]|2[0-2])/.test(scenario);
  const source = hasShowSamples
    ? [...listed, ...showSampleDevices(listed[0])]
    : listed;
  const assigned = (device: Device, i: number) => {
    const group = groups[i % groups.length];
    return { ...device, group_id: group.id, group_path: group.name };
  };
  const devices = benchmark
    ? Array.from({ length: 400 }, (_, i) => {
        const id = `EQP-${String(i + 1).padStart(4, '0')}`;
        return assigned({ ...source[0], id, name: id, active: true }, i);
      })
    : source.map(assigned);
  return {
    ...result,
    data: { ...result.data, devices, groups, total_devices: devices.length },
  };
}

function menuLogRows(rows: LogRow[]) {
  const source = rows[0];
  if (!source) return rows;
  return [
    ...rows,
    { ...source, severity: 'error', message: 'Falha de leitura da fixture' },
    {
      ...source,
      severity: 'warning',
      message: 'Aviso de interface da fixture',
    },
    { ...source, message: 'Configuração alterada by script da fixture' },
    {
      ...source,
      category: 'access',
      message: 'user operador-fixture logged in from 192.0.2.25 via ssh',
    },
    {
      ...source,
      category: 'access',
      message: 'user coletor-fixture logged in from 192.0.2.10 via ssh',
      own: true,
    },
  ];
}

async function readMenuLog(read: LogRead, args: unknown[]) {
  const result = await read(...args);
  const rows = menuLogRows(result.data.rows);
  return { ...result, data: { ...result.data, rows, total: rows.length } };
}

function menuEvents() {
  const now = Date.now();
  const data = collectorEvents('collector-events', now);
  const source = data.rows[0];
  const additions = [
    ['OFFLINE', 'Equipamento fora do ar'],
    ['ANOMALY', 'Leitura fora da faixa'],
    ['AP_CHANGED', 'Cliente trocou de AP'],
    ['REBOOT', 'Equipamento reiniciou'],
  ].map(([kind, after], i) => {
    const stamp = new Date(now - (i + 1) * 60_000).toISOString();
    return {
      ...source,
      kind,
      subject: after,
      after,
      started_at: stamp,
      ended_at: stamp,
    };
  });
  const rows = [...data.rows, ...additions];
  return {
    code: 'OK',
    profile_id: 'visual',
    activation_id: 'fixture',
    data: { ...data, rows, total: rows.length },
  };
}

function prepareSessionTableLayout(scene: string) {
  if (!['r1210-03-menu-sessao', 'r1210-13-cabecalho-fixo'].includes(scene))
    return;
  saveLocalTable(localTableKey('visual', 'ppp-sessions-all'), {
    columns: [
      'client',
      'address',
      'profile',
      'download',
      'upload',
      'uptime',
      'state',
      'concentrator',
      'linked_device',
    ],
    added_columns: ['signal_ap', 'signal_cpe'],
    filters: {},
    search: '',
    sort: null,
    manual: [],
    page_size: 50,
  });
}

export function prepareMenuLayout(scene: string, theme: string) {
  prepareSessionTableLayout(scene);
  const app = (
    window as unknown as {
      go: { presentation: { App: Record<string, unknown> } };
    }
  ).go.presentation.App;
  const account = {
    ...sessionAccount('visual'),
    activation_id: 'fixture',
    name: 'Administrador',
    open_company: true,
    companies: [{ id: 'visual', name: 'Empresa-0001' }],
    theme,
  };
  const log = app.ListDeviceLog as LogRead;
  const list = app.ListEquipment as InventoryRead;
  const filtered = app.ListEquipmentFiltered as InventoryRead;
  Object.assign(app, {
    Status: async () => account,
    GetBrand: async () => account,
    OpenWindow: async (route: string) => {
      const url = new URL(location.href);
      url.hash = 'win:' + route;
      return window.open(url.href, '_blank') ? 'OK' : 'WINDOW_LIMIT';
    },
    SetWorkspaceWindowTitle: async () => 'OK',
    ...(scene.startsWith('r1210-18') && {
      ListEvents: async () => menuEvents(),
    }),
    ...(scene.startsWith('r1210-22') && {
      CollectorStatus: async () => ({
        code: 'OK',
        host: '192.0.2.10',
        selected: true,
        connected: true,
        company_name: 'Empresa-0001',
      }),
    }),
    ...(scene.startsWith('r1210-16') ||
    scene.startsWith('r1210-17') ||
    scene.startsWith('r1210-20')
      ? {
          ListDeviceLog: (...args: unknown[]) => readMenuLog(log, args),
        }
      : {}),
    ListEquipment: async (...args: unknown[]) =>
      menuInventory(await list(...args), scene),
    ListEquipmentFiltered: async (...args: unknown[]) =>
      menuInventory(await filtered(...args), scene),
  });
}
