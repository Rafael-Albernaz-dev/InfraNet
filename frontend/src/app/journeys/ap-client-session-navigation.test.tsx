import {
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from '@testing-library/react';
import { beforeEach, expect, it, vi } from 'vitest';
import App from '../App';
import {
  access,
  equipmentAPI,
  pppoeAPI,
  pppoeDiagnosticAPI,
  pppoeReadAPI,
  radioAPI,
} from '../../platform/wails/presentation';
import type { Device } from '../../features/equipment/equipment-api';
import type {
  PPResult,
  PPRow,
  Result,
} from '../../platform/wails/presentation';
import {
  RadioRoles,
  RadioTransports,
} from '../../features/equipment/radio-contract';
import { reading as syntheticReading } from '../../shared/testing/radio-test-fixtures';

vi.mock('../../platform/wails/presentation', async () =>
  (await import('../../shared/testing/presentation-mock')).presentationMock({}),
);

const concentrator = {
  id: 'ccr-fixture',
  name: 'CCR fixture',
  role: 'concentrator',
  address: '192.0.2.1',
  port: 22,
  transport: RadioTransports.ssh,
  revision: 1,
  active: true,
  fingerprint: 'pinned',
} as Device;

const ap = {
  id: 'ap-fixture',
  name: 'AP Setorial 1',
  role: RadioRoles.ap,
  address: '192.0.2.2',
  port: 22,
  transport: RadioTransports.ssh,
  revision: 1,
  active: true,
  fingerprint: 'pinned',
} as Device;

const sessionRow: PPRow = {
  row_id: 'row-ap-client',
  remote_id: '*1',
  session_id: '1',
  login: 'cliente-ap-01',
  client: 'Cliente Sintético 01',
  address: '198.51.100.42',
  caller_id: '02:00:5E:00:00:01',
  state: 'ONLINE',
  uptime: { known: true, min: 3600e9, max: 3600e9 },
  duplicates: 0,
};

const account = (): Result => ({
  code: 'OK',
  request_id: 'fixture',
  instance_id: 'one',
  activation_id: 'activation',
  profile_id: 'company',
  heartbeat: 0,
  setup: false,
  authenticated: true,
  name: 'fixture',
  theme: 'light',
  recovery: '',
  companies: [{ id: 'company', name: 'Empresa um' }],
});

const pp = (data: PPResult['data'] = { total: 0 }): PPResult => ({
  code: 'OK',
  profile_id: 'company',
  activation_id: 'activation',
  data,
});

const equip = {
  code: 'OK',
  profile_id: 'company',
  activation_id: 'activation',
  data: {
    devices: [ap, concentrator],
    device: ap,
    credentials: [],
    next_cursor: 0,
    total_devices: 2,
    vault_available: true,
  },
};

beforeEach(() => {
  vi.resetAllMocks();
  vi.mocked(access.status).mockResolvedValue(account());
  vi.mocked(access.selectCompany).mockResolvedValue(account());
  vi.mocked(access.getBrand).mockResolvedValue(account());
  vi.mocked(equipmentAPI.list).mockResolvedValue(equip);
  vi.mocked(equipmentAPI.get).mockImplementation(async (_p, _a, id) => ({
    ...equip,
    data: { ...equip.data, device: id === ap.id ? ap : concentrator },
  }));
  vi.mocked(equipmentAPI.credentials).mockResolvedValue(equip);
  vi.mocked(radioAPI.current).mockResolvedValue({
    code: 'OK',
    profile_id: 'company',
    activation_id: 'activation',
    data: {
      reading: {
        ...syntheticReading,
        device_id: ap.id,
        observed_at: new Date().toISOString(),
        clients: [
          {
            ...syntheticReading.clients[0],
            mac: '02:00:5E:00:00:01',
            login: 'cliente-ap-01',
            cpe_id: 'cpe-01',
            session: {
              concentrator_id: concentrator.id,
              observation_id: 'obs-ap',
              row_id: sessionRow.row_id,
              client: 'Cliente Sintético 01',
              address: sessionRow.address,
            },
          },
          {
            ...syntheticReading.clients[0],
            mac: '02:00:5E:00:00:02',
            login: 'login-sem-sessao',
            last_ip: '',
            session: undefined,
          },
        ],
      },
      total: 2,
      more: false,
      next_offset: 0,
    },
  });
  vi.mocked(radioAPI.link).mockResolvedValue({
    code: 'OK',
    profile_id: 'company',
    activation_id: 'activation',
    data: { total: 0, more: false, next_offset: 0 },
  });
  vi.mocked(pppoeAPI.current).mockResolvedValue(
    pp({
      current: {
        observation_id: 'obs-ap',
        count: 1,
        context_omitted: true,
        provenance: { ended_at: new Date().toISOString() },
        quality: { status: 'complete' },
      },
      total: 1,
    }),
  );
  vi.mocked(pppoeAPI.references).mockResolvedValue(
    pp({ references: [], total: 0 }),
  );
  vi.mocked(pppoeAPI.list).mockResolvedValue(
    pp({ rows: [sessionRow], total: 1 }),
  );
  vi.mocked(pppoeAPI.detail).mockResolvedValue(
    pp({ rows: [sessionRow], total: 1 }),
  );
  vi.mocked(pppoeReadAPI.cancel).mockResolvedValue(pp());
  vi.mocked(pppoeReadAPI.cancelOperation).mockResolvedValue(pp());
  vi.mocked(pppoeDiagnosticAPI.current).mockResolvedValue(pp());
  vi.mocked(pppoeDiagnosticAPI.list).mockResolvedValue(pp());
});

async function openAPClients() {
  render(<App />);
  fireEvent.doubleClick(await screen.findByText('Empresa um'));
  fireEvent.click(await screen.findByRole('link', { name: 'Equipamentos' }));
  fireEvent.doubleClick(
    await screen.findByRole('cell', { name: 'AP Setorial 1' }),
  );
  fireEvent.click(await screen.findByRole('tab', { name: 'Clientes' }));
  return screen.findByRole('table');
}

async function expectStandaloneSession() {
  const session = await screen.findByRole(
    'region',
    { name: 'Detalhes da sessão', busy: false },
    { timeout: 3000 },
  );
  expect(
    await within(session).findByRole(
      'heading',
      { name: /cliente-ap-01/ },
      { timeout: 3000 },
    ),
  ).toBeVisible();
  expect(
    await within(session).findByText('198.51.100.42', {}, { timeout: 3000 }),
  ).toBeVisible();
  expect(within(session).getByRole('tab', { name: 'Resumo' })).toHaveAttribute(
    'aria-selected',
    'true',
  );
  expect(screen.queryByRole('heading', { name: 'CCR fixture' })).toBeNull();
  expect(screen.queryByRole('tab', { name: /^PPP$/ })).toBeNull();
  expect(screen.getAllByRole('tab', { name: 'Resumo' })).toHaveLength(1);
  expect(
    screen.getByRole('main').ownerDocument.defaultView?.location.hash,
  ).toBe('#sessao/cliente-ap-01');
}

it('opens PPPoE session on its own screen with loaded summary on login link click from AP Clients', async () => {
  const table = await openAPClients();
  fireEvent.click(within(table).getByRole('link', { name: /cliente-ap-01/ }));
  await expectStandaloneSession();
});

it('requests the current PPP observation while the AP journey waits for the concentrator sheet', async () => {
  const table = await openAPClients();
  const get = vi.mocked(equipmentAPI.get);
  const original = get.getMockImplementation()!;
  let release = () => {};
  get.mockImplementation((...args) => {
    if (args[2] !== concentrator.id) return original(...args);
    return new Promise((resolve) => {
      release = () => void original(...args).then(resolve);
    });
  });
  fireEvent.click(within(table).getByRole('link', { name: /cliente-ap-01/ }));
  await waitFor(() =>
    expect(pppoeAPI.current).toHaveBeenCalledWith(
      'company',
      'activation',
      concentrator.id,
    ),
  );
  expect(
    screen.queryByRole('region', { name: 'Detalhes da sessão', busy: false }),
  ).toBeNull();
  get.mockImplementation(original);
  release();
  await expectStandaloneSession();
  expect(pppoeAPI.current).toHaveBeenCalledTimes(1);
});

it('opens PPPoE session on its own screen with loaded summary on row double click from AP Clients', async () => {
  const table = await openAPClients();
  const row = within(table).getByRole('row', { name: /cliente-ap-01/ });
  fireEvent.doubleClick(row);
  await expectStandaloneSession();
});

it('opens Client in AP with reason when login has no known concentrator session', async () => {
  const table = await openAPClients();
  fireEvent.click(
    within(table).getByRole('link', { name: /login-sem-sessao/ }),
  );
  expect(
    await screen.findByRole('region', { name: 'Cliente no AP' }),
  ).toBeVisible();
  expect(await screen.findByText('Visto pelo AP')).toBeVisible();
  expect(screen.getByText('Login não achado')).toBeVisible();
});

it('reactivates the original AP tab and forwards to the same login tab', async () => {
  const table = await openAPClients();
  const tabs = within(screen.getByRole('tablist', { name: 'Abas abertas' }));
  const origin = tabs.getByRole('tab', { selected: true });
  fireEvent.click(within(table).getByRole('link', { name: /cliente-ap-01/ }), {
    ctrlKey: true,
    shiftKey: true,
  });
  await expectStandaloneSession();
  const login = tabs.getByRole('tab', { selected: true });
  expect(login).not.toBe(origin);
  fireEvent.click(screen.getByRole('button', { name: 'Voltar' }));
  expect(
    await screen.findByRole('tab', { name: 'Clientes', selected: true }),
  ).toBeVisible();
  expect(tabs.getByRole('tab', { selected: true })).toBe(origin);
  fireEvent(
    screen.getByRole('main').ownerDocument,
    new CustomEvent('infranet-navigation', {
      detail: { direction: 'forward' },
    }),
  );
  await expectStandaloneSession();
  expect(tabs.getByRole('tab', { selected: true })).toBe(login);
});
