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
  tablePreferenceAPI,
  type Result,
} from '../../platform/wails/presentation';
import {
  RadioCodes,
  RadioRoles,
  RadioTransports,
} from '../../features/equipment/radio-contract';
import type { Device } from '../../features/equipment/equipment-api';
import {
  localShowKey,
  readLocalShow,
} from '../../shared/ui/local-table-storage';

vi.mock('../../platform/wails/presentation', async (importOriginal) =>
  (await import('../../shared/testing/presentation-mock')).presentationMock(
    {},
    Object.fromEntries(
      Object.entries(
        await importOriginal<Record<string, Record<string, unknown>>>(),
      ).filter(
        ([name]) =>
          !['access', 'equipmentAPI', 'tablePreferenceAPI'].includes(name),
      ),
    ),
  ),
);

const now = new Date().toISOString();
const groups = [
  { id: 'g-norte', parent_id: '', name: 'Região Norte' },
  { id: 'g-sul', parent_id: '', name: 'Região Sul' },
];
const pulse = { state: 'ONLINE', since: now, checked_at: now, last_reply: now };

function makeDevice(partial: Partial<Device> & { id: string; name: string }) {
  return {
    role: RadioRoles.ap,
    address: '192.0.2.10',
    port: 22,
    transport: RadioTransports.ssh,
    revision: 1,
    active: true,
    pulse,
    ...partial,
  } as Device;
}

const devices: Device[] = [
  makeDevice({
    id: 'ccr-1',
    name: 'CCR-CENTRO',
    role: 'concentrator',
    address: '192.0.2.1',
    group_id: 'g-norte',
    group_path: 'Região Norte',
  }),
  makeDevice({
    id: 'ap-1',
    name: 'AP-NORTE',
    role: RadioRoles.ap,
    address: '192.0.2.20',
    group_id: 'g-norte',
    group_path: 'Região Norte',
  }),
  makeDevice({
    id: 'cpe-1',
    name: 'CPE-0001',
    role: RadioRoles.cpe,
    address: '192.0.2.101',
    group_id: 'g-norte',
    group_path: 'Região Norte',
  }),
  makeDevice({
    id: 'cpe-2',
    name: 'CPE-0002',
    role: RadioRoles.cpe,
    address: '192.0.2.102',
    group_id: 'g-norte',
    group_path: 'Região Norte',
    access_failure: { code: RadioCodes.REMOTE_AUTH_FAILED },
  }),
  makeDevice({
    id: 'cpe-3',
    name: 'CPE-0003',
    role: RadioRoles.cpe,
    address: '192.0.2.103',
    group_id: 'g-sul',
    group_path: 'Região Sul',
    credential_id: 'cred-cpe-sul',
  }),
];

const credentials = [
  {
    id: 'cred-cpe-sul',
    alias: 'Credencial Exclusiva Sul',
    revision: 1,
    user: 'operador',
    links: 1,
  },
];

const account: Result = {
  code: 'OK',
  request_id: 'synthetic',
  instance_id: 'one',
  activation_id: 'a',
  profile_id: 'company',
  heartbeat: 0,
  setup: false,
  authenticated: true,
  name: 'user',
  theme: 'light',
  recovery: '',
  companies: [{ id: 'company', name: 'Empresa exemplo' }],
};

const listReply = {
  code: 'OK',
  profile_id: 'company',
  activation_id: 'a',
  data: {
    devices,
    groups,
    models: [],
    credentials,
    next_cursor: 0,
    total_devices: devices.length,
    vault_available: true,
  },
};

beforeEach(() => {
  localStorage.clear();
  vi.clearAllMocks();
  vi.mocked(access.status).mockResolvedValue(account);
  vi.mocked(access.selectCompany).mockResolvedValue(account);
  vi.mocked(access.getBrand).mockResolvedValue(account);
  vi.mocked(equipmentAPI.list).mockResolvedValue(listReply);
  vi.mocked(equipmentAPI.credentials).mockResolvedValue(listReply);
});

async function openEquipmentList() {
  const view = render(<App />);
  fireEvent.doubleClick(await screen.findByText('Empresa exemplo'));
  await screen.findByRole('heading', { name: 'Visão geral' });
  const nav = screen.getByRole('navigation', { name: 'Menu' });
  fireEvent.click(within(nav).getByRole('link', { name: 'Equipamentos' }));
  await screen.findByRole('cell', { name: 'CCR-CENTRO' });
  return view;
}

it('hides CPEs by default via Mostrar, counts with filters, persists across remount and reveals on Papel: CPE', async () => {
  const first = await openEquipmentList();

  expect(screen.getByRole('cell', { name: 'CCR-CENTRO' })).toBeVisible();
  expect(screen.getByRole('cell', { name: 'AP-NORTE' })).toBeVisible();
  expect(
    screen.queryByRole('cell', { name: 'CPE-0001' }),
  ).not.toBeInTheDocument();
  expect(screen.getByText('2 linhas')).toBeVisible();
  expect(screen.getByText(/1 equipamento sem acesso:/)).toBeVisible();
  expect(
    screen.getByText(/3 linhas ocultas pelo Mostrar: CPEs \(3\)/),
  ).toBeVisible();
  expect(screen.getByRole('button', { name: 'Mostrar' })).toHaveTextContent(
    'Mostrar · 1 oculto ▾',
  );
  expect(
    screen.queryByRole('button', { name: 'Limpar filtros' }),
  ).not.toBeInTheDocument();

  fireEvent.click(screen.getByRole('button', { name: 'Ver' }));
  expect(screen.getByRole('cell', { name: 'CPE-0002' })).toBeVisible();
  expect(
    screen.queryByRole('cell', { name: 'CCR-CENTRO' }),
  ).not.toBeInTheDocument();
  fireEvent.click(screen.getByRole('button', { name: 'Limpar filtros' }));

  fireEvent.click(screen.getByRole('button', { name: /Grupos: todos/ }));
  const north = screen.getByRole('checkbox', { name: /Região Norte/ });
  fireEvent.click(north);
  fireEvent.keyDown(north, { key: 'Escape' });
  expect(
    screen.getByText(/2 linhas ocultas pelo Mostrar: CPEs \(2\)/),
  ).toBeVisible();
  fireEvent.click(screen.getByRole('button', { name: 'Limpar filtros' }));
  expect(
    screen.getByText(/3 linhas ocultas pelo Mostrar: CPEs \(3\)/),
  ).toBeVisible();

  fireEvent.click(screen.getByRole('button', { name: 'Mostrar' }));
  const showMenu = screen.getByRole('menu', { name: 'Mostrar' });
  const cpeCheck = within(showMenu).getByRole('checkbox', { name: /CPEs/i });
  expect(cpeCheck).not.toBeChecked();
  fireEvent.click(cpeCheck);
  expect(cpeCheck).toBeChecked();
  expect(screen.getByRole('cell', { name: 'CPE-0001' })).toBeVisible();
  expect(screen.getByRole('cell', { name: 'CPE-0002' })).toBeVisible();
  expect(screen.getByRole('cell', { name: 'CPE-0003' })).toBeVisible();
  expect(screen.getByText('5 linhas')).toBeVisible();
  expect(screen.getByText(/1 equipamento sem acesso:/)).toBeVisible();

  await waitFor(() =>
    expect(readLocalShow(localShowKey('user', 'equipamentos'))?.cpes).toBe(
      true,
    ),
  );
  expect(tablePreferenceAPI.get).not.toHaveBeenCalled();
  expect(tablePreferenceAPI.set).not.toHaveBeenCalled();

  first.unmount();
  await openEquipmentList();
  expect(screen.getByRole('cell', { name: 'CPE-0001' })).toBeVisible();

  fireEvent.click(screen.getByRole('button', { name: 'Mostrar' }));
  fireEvent.click(
    within(screen.getByRole('menu', { name: 'Mostrar' })).getByRole(
      'checkbox',
      { name: /CPEs/i },
    ),
  );
  expect(
    screen.queryByRole('cell', { name: 'CPE-0001' }),
  ).not.toBeInTheDocument();

  fireEvent.change(screen.getByRole('combobox', { name: 'Papel' }), {
    target: { value: RadioRoles.cpe },
  });
  expect(screen.getByRole('cell', { name: 'CPE-0001' })).toBeVisible();
  expect(screen.getByRole('cell', { name: 'CPE-0002' })).toBeVisible();
  expect(screen.getByRole('cell', { name: 'CPE-0003' })).toBeVisible();
  expect(
    screen.queryByRole('cell', { name: 'CCR-CENTRO' }),
  ).not.toBeInTheDocument();
});

it('counts hidden CPEs using the same column search as DataTable and shows singular text for 1 CPE', async () => {
  await openEquipmentList();
  fireEvent.change(screen.getByLabelText('Buscar em todas as colunas'), {
    target: { value: 'Credencial Exclusiva Sul' },
  });
  expect(
    screen.getByText(/1 linha oculta pelo Mostrar: CPEs \(1\)/),
  ).toBeVisible();
  fireEvent.click(screen.getByRole('button', { name: 'Mostrar' }));
  fireEvent.click(
    within(screen.getByRole('menu', { name: 'Mostrar' })).getByRole(
      'checkbox',
      { name: /CPEs/i },
    ),
  );
  expect(screen.getByRole('cell', { name: 'CPE-0003' })).toBeVisible();
  expect(screen.getByText('1 linha')).toBeVisible();
});
