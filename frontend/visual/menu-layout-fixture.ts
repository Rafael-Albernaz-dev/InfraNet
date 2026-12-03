import type { LogRow } from '../src/platform/wails/device-log';
import type { Device } from '../src/features/equipment/equipment-api';
import { sessionAccount } from '../src/shared/testing/session-account-fixture';

type InventoryResult = { data: { devices: Device[]; total_devices: number } };
type LogRead = (
  ...args: unknown[]
) => Promise<{ data: { rows: LogRow[]; total: number } }>;
type InventoryRead = (...args: unknown[]) => Promise<InventoryResult>;

function menuInventory(result: InventoryResult, benchmark: boolean) {
  const names = benchmark
    ? Array.from({ length: 15 }, (_, i) => `Grupo ${i + 1}`)
    : ['Região Centro', 'Região Norte', 'Região Sul'];
  const groups = names.map((name, i) => ({
    id: `group-${i}`,
    parent_id: '',
    name,
  }));
  const source = result.data.devices;
  if (!source.length) return result;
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

export function prepareMenuLayout(scene: string, theme: string) {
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
  const benchmark = scene === 'ws-group-benchmark';
  const log = app.ListDeviceLog as LogRead;
  const list = app.ListEquipment as InventoryRead;
  const filtered = app.ListEquipmentFiltered as InventoryRead;
  Object.assign(app, {
    Status: async () => account,
    GetBrand: async () => account,
    SetWorkspaceWindowTitle: async () => 'OK',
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
      menuInventory(await list(...args), benchmark),
    ListEquipmentFiltered: async (...args: unknown[]) =>
      menuInventory(await filtered(...args), benchmark),
  });
}
