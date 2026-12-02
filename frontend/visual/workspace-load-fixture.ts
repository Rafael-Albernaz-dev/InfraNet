import { RadioTransports } from '../src/features/equipment/radio-contract';
import { sessionAccount } from '../src/shared/testing/session-account-fixture';
import type { Device } from '../src/features/equipment/equipment-api';

const tabs = [
  ['equipamentos', 'Equipamentos'],
  ['ppp/sessoes', 'PPP · Sessões PPPoE'],
  ['ficha/CCR-CENTRO', 'CCR-CENTRO'],
  ['ficha/CCR-NORTE', 'CCR-NORTE'],
  ['eventos', 'Eventos'],
  ['saude', 'Saúde da coleta'],
  ['visao', 'Visão geral'],
].map(([route, label], i) => ({ id: 'fixture-' + i, route, label }));

const sleep = (ms: number) => new Promise<void>((done) => setTimeout(done, ms));

type FixtureBinding = Record<string, (...args: never[]) => Promise<unknown>>;

function fixtureDevice(i: number): Device {
  const name =
    ['CCR-CENTRO', 'CCR-NORTE'][i] || 'EQP-' + String(i).padStart(4, '0');
  return {
    id: name,
    name,
    role: i < 2 ? 'concentrator' : 'other',
    address: '192.0.2.' + (1 + (i % 254)),
    port: 22,
    transport: RadioTransports.ssh,
    block: '',
    trust_origin: 'first-connection',
    fingerprint: 'SHA256:fixture',
    credential_id: 'concentrator',
    group_path: i < 2 ? 'Região Centro' : undefined,
    revision: 1,
    active: true,
  };
}

function fixtureEntries() {
  return Array.from({ length: 20_000 }, (_, i) => ({
    id: 'row-' + i,
    kind: 'session',
    device_id: tabs[2 + (i % 2)].label,
    name: 'cliente-' + String(i).padStart(5, '0'),
  }));
}

function installWorkspaceBindings(scene: string, theme: string) {
  const fixture = (
    window as unknown as { go: { presentation: { App: FixtureBinding } } }
  ).go.presentation.App;
  const account = {
    ...sessionAccount('visual'),
    activation_id: 'fixture',
    name: 'Administrador',
    theme,
    open_company: true,
    companies: [{ id: 'visual', name: 'Empresa-0001' }],
  };
  const devices = Array.from({ length: 2000 }, (_, i) => fixtureDevice(i));
  const byID = new Map(devices.map((d) => [d.id, d]));
  const entries = fixtureEntries();
  const result = (data: object) => ({
    code: 'OK',
    profile_id: 'visual',
    activation_id: 'fixture',
    data,
  });
  const inventory = async () => {
    if (scene.startsWith('carga-') && scene !== 'carga-05-aba-ficha')
      await new Promise(() => {});
    await sleep(120);
    return result({
      devices,
      total_devices: devices.length,
      vault_available: true,
      next_cursor: 0,
    });
  };
  const listPPP = async (
    _p: string,
    _a: string,
    device: string,
    query: { page_size: number },
    cursor: string,
  ) => {
    if (scene === 'carga-05-aba-ficha') await new Promise(() => {});
    await sleep(120);
    const rows = device
      ? entries.filter((entry) => entry.device_id === device)
      : entries;
    const offset = Number(cursor) || 0;
    const end = offset + query.page_size;
    return result({
      entries: rows.slice(offset, end),
      total: rows.length,
      next_cursor: end < rows.length ? String(end) : '',
    });
  };
  Object.assign(fixture, {
    Status: async () => account,
    GetBrand: async () => account,
    SetWorkspaceWindowTitle: async () => 'OK',
    EquipmentCounters: async () => result({ trashed_count: 1 }),
    ListEquipment: inventory,
    ListEquipmentFiltered: inventory,
    ListPPP: listPPP,
    ...(scene === 'carga-05-aba-ficha' && {
      GetPPPoECurrent: () => new Promise(() => {}),
    }),
    GetEquipment: async (_p: string, _a: string, id: string) => {
      await sleep(120);
      return result({ device: byID.get(id) });
    },
  });
}

export function prepareWorkspaceLoad(scene: string, theme: string) {
  const items =
    scene === 'ws-load-benchmark'
      ? tabs
      : tabs.filter(
          ({ route }) =>
            route ===
            (scene === 'carga-05-aba-ficha'
              ? 'ficha/CCR-CENTRO'
              : 'equipamentos'),
        );
  localStorage.setItem(
    'infranet:ws-tabs:v1:visual',
    JSON.stringify({ tabs: items, activeIndex: items.length - 1 }),
  );
  installWorkspaceBindings(scene, theme);
}
