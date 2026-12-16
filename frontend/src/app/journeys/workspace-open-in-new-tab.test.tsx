import {
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from '@testing-library/react';
import { beforeEach, expect, it, vi } from 'vitest';
import App from '../App';
import { waitForSessionReady } from '../../shared/testing/session-ready';
import {
  access,
  equipmentAPI,
  pppCatalogAPI,
  pppoeAPI,
  radioAPI,
} from '../../platform/wails/presentation';
import {
  sessionAccount as account,
  sessionDevice as concentrator,
  sessionEnlace,
  sessionPP as pp,
  sessionRows as rows,
} from '../../shared/testing/session-account-fixture';
import {
  RadioRoles,
  RadioTransports,
} from '../../features/equipment/radio-contract';

vi.mock('../../platform/wails/console', () => ({
  consoleAPI: { openWindow: vi.fn(), waitWindow: vi.fn() },
}));
vi.mock('../../features/terminal/console-emulator', () => ({
  createEmulator: () => ({
    emulator: { write: vi.fn(), writeln: vi.fn() },
    dispose: vi.fn(),
  }),
}));

vi.mock('../../platform/wails/presentation', async (importOriginal) =>
  (await import('../../shared/testing/presentation-mock')).presentationMock(
    {},
    Object.fromEntries(
      Object.entries(
        await importOriginal<Record<string, Record<string, unknown>>>(),
      ).filter(
        ([name]) =>
          ![
            'access',
            'equipmentAPI',
            'pppCatalogAPI',
            'pppoeAPI',
            'pppoeReadAPI',
            'pppoeDiagnosticAPI',
            'radioAPI',
            'deviceMonitoringAPI',
          ].includes(name),
      ),
    ),
  ),
);

const apDevice = {
  id: 'ap-1',
  name: 'AP-Norte',
  role: RadioRoles.ap,
  address: '192.0.2.20',
  port: 22,
  transport: RadioTransports.ssh,
  active: true,
  revision: 1,
  fingerprint: 'pinned',
  radio_summary: {
    family: 'mikrotik',
    role: RadioRoles.ap,
    mode: RadioRoles.ap,
    clients: 1,
  },
};

const cpeDevice = {
  id: 'cpe-1',
  name: 'CPE-Maria',
  role: RadioRoles.cpe,
  address: '192.0.2.30',
  port: 22,
  transport: RadioTransports.ssh,
  active: true,
  revision: 1,
  fingerprint: 'pinned',
  radio_summary: {
    family: 'mikrotik',
    role: RadioRoles.cpe,
    mode: 'station',
  },
};

const allDevices = [concentrator, apDevice, cpeDevice];

function equipmentResponse(device?: (typeof allDevices)[number]) {
  return {
    code: 'OK',
    profile_id: 'company',
    activation_id: 'activation',
    data: {
      devices: allDevices,
      device,
      total: allDevices.length,
      total_devices: allDevices.length,
      credentials: [],
      vault_available: true,
    },
  };
}

function setupWorkspaceMocks() {
  vi.resetAllMocks();
  localStorage.clear();
  vi.mocked(access.status).mockResolvedValue(account());
  vi.mocked(access.selectCompany).mockImplementation(async (id) => account(id));
  vi.mocked(access.getBrand).mockResolvedValue(account());
  vi.mocked(equipmentAPI.list).mockResolvedValue(equipmentResponse() as never);
  vi.mocked(equipmentAPI.credentials).mockResolvedValue(
    equipmentResponse() as never,
  );
  vi.mocked(equipmentAPI.get).mockImplementation(async (_p, _a, id) => {
    const found = allDevices.find((d) => d.id === id) || concentrator;
    return equipmentResponse(found) as never;
  });
  vi.mocked(radioAPI.enlace).mockResolvedValue(sessionEnlace);
  vi.mocked(radioAPI.current).mockImplementation(async (_p, _a, id) => {
    if (id === 'ap-1') {
      return {
        code: 'OK',
        profile_id: 'company',
        activation_id: 'activation',
        data: {
          reading: {
            observed_at: '2026-11-30T12:00:00Z',
            family: 'mikrotik',
            role: RadioRoles.ap,
            perspective: 'AP',
            mode: RadioRoles.ap,
            interfaces: [],
            metrics: [],
            clients: [
              {
                mac: '02:00:00:00:00:02',
                name: 'Cliente Maria',
                login: 'primeiro',
                cpe_id: 'cpe-1',
                wireless_uptime: '1w2d03:04:05',
                metrics: [],
                session: {
                  concentrator_id: concentrator.id,
                  observation_id: 'obs',
                  row_id: 'row-0',
                  address: '192.0.2.20',
                },
              },
            ],
          },
        },
      } as never;
    }
    return {
      code: 'OK',
      profile_id: 'company',
      activation_id: 'activation',
      data: {
        reading: {
          observed_at: '2026-11-30T12:00:00Z',
          family: 'mikrotik',
          role: RadioRoles.cpe,
          perspective: 'CPE',
          mode: 'station',
          interfaces: [],
          metrics: [],
        },
      },
    } as never;
  });
  vi.mocked(pppCatalogAPI.list).mockResolvedValue({
    code: 'OK',
    profile_id: 'company',
    activation_id: 'activation',
    data: {
      entries: [
        {
          kind: 'session',
          name: 'primeiro',
          device_id: concentrator.id,
          concentrator: concentrator.name,
          observation_id: 'obs',
          state: 'ONLINE',
          session: { ...rows[0], login: 'primeiro', state: 'ONLINE' },
        },
      ],
      total: 1,
    },
  } as never);
  vi.mocked(pppoeAPI.current).mockResolvedValue(
    pp({
      current: {
        observation_id: 'obs',
        count: 1,
        context_omitted: false,
        provenance: { ended_at: '2026-11-30T12:00:00Z' },
        quality: { status: 'complete' },
      },
      total: 1,
    }),
  );
  vi.mocked(pppoeAPI.list).mockResolvedValue(
    pp({ rows: [rows[0]], total: 1, next_cursor: '' }),
  );
  vi.mocked(pppoeAPI.detail).mockResolvedValue(
    pp({ rows: [rows[0]], total: 1 }),
  );
  vi.mocked(pppoeAPI.references).mockResolvedValue(
    pp({ references: [], total: 0 }),
  );
}

async function openWorkspace() {
  render(<App />);
  fireEvent.doubleClick(await screen.findByText('Empresa um'));
  await screen.findByRole('tablist', { name: /Abas abertas/i });
  return screen.getByRole('navigation', { name: 'Menu' });
}

beforeEach(setupWorkspaceMocks);

it('opens a PPPoE session in a new tab without falling back to Equipamentos', async () => {
  const nav = await openWorkspace();
  fireEvent.click(within(nav).getByRole('link', { name: /^PPP/i }));
  const [sessionBtn] = await screen.findAllByText('primeiro');
  const sessionRow = sessionBtn.closest('tr')!;
  fireEvent.contextMenu(sessionRow);

  const menu = await screen.findByRole('menu');
  fireEvent.click(
    within(menu).getByRole('menuitem', { name: /Abrir em nova aba/i }),
  );

  await waitFor(() => {
    const wsTabs = within(
      screen.getByRole('tablist', { name: /Abas abertas/i }),
    ).getAllByRole('tab');
    expect(wsTabs).toHaveLength(2);
    expect(wsTabs[0]).toHaveTextContent(/PPP/i);
    expect(wsTabs[0]).toHaveAttribute('aria-selected', 'true');
    expect(wsTabs[1]).toHaveTextContent('primeiro');
    expect(wsTabs[1]).toHaveAttribute('aria-selected', 'false');
    expect(wsTabs[1]).toHaveClass('fundo');
  });

  expect(
    screen.getByText(/Aberta em nova aba: primeiro\. Você continua aqui\./i),
  ).toBeVisible();
  fireEvent.click(
    within(screen.getByRole('tablist', { name: /Abas abertas/i })).getAllByRole(
      'tab',
    )[1],
  );
  await waitFor(() => {
    expect(screen.getByRole('heading', { name: /primeiro/i })).toBeVisible();
  });
  expect(screen.queryByRole('heading', { name: /^Equipamentos$/i })).toBeNull();
});

it('opens a CPE from AP > Clientes in a new tab preserving the AP tab', async () => {
  const nav = await openWorkspace();
  fireEvent.click(within(nav).getByRole('link', { name: /^Equipamentos/i }));
  const apCell = await screen.findByText('AP-Norte');
  fireEvent.contextMenu(apCell.closest('tr')!);
  const openMenu = await screen.findByRole('menu');
  fireEvent.click(
    within(openMenu).getByRole('menuitem', { name: /^Abrir\s*Enter$/i }),
  );

  await screen.findByRole('heading', { name: /AP-Norte/i });
  const clientesTab = await screen.findByRole('tab', { name: /Clientes/i });
  fireEvent.click(clientesTab);

  const cpeLink = await screen.findByRole('link', { name: 'CPE-Maria' });
  fireEvent.contextMenu(cpeLink);

  const menu = await screen.findByRole('menu');
  fireEvent.click(
    within(menu).getByRole('menuitem', { name: /Abrir em nova aba/i }),
  );

  await waitFor(() => {
    const wsTabs = within(
      screen.getByRole('tablist', { name: /Abas abertas/i }),
    ).getAllByRole('tab');
    expect(wsTabs).toHaveLength(2);
    expect(wsTabs[0]).toHaveTextContent('AP-Norte');
    expect(wsTabs[0]).toHaveAttribute('aria-selected', 'true');
    expect(wsTabs[1]).toHaveTextContent('CPE-Maria');
    expect(wsTabs[1]).toHaveAttribute('aria-selected', 'false');
  });

  fireEvent.click(
    within(screen.getByRole('tablist', { name: /Abas abertas/i })).getAllByRole(
      'tab',
    )[1],
  );
  expect(
    await screen.findByRole('heading', { name: /CPE-Maria/i }),
  ).toBeVisible();
});

it('opens a device from Equipamentos list in a new tab and supports Ctrl+click and Ctrl+Shift+click', async () => {
  const nav = await openWorkspace();
  fireEvent.click(within(nav).getByRole('link', { name: /^Equipamentos/i }));
  const apRow = (await screen.findByText('AP-Norte')).closest('tr')!;
  fireEvent.contextMenu(apRow);

  const menu = await screen.findByRole('menu');
  fireEvent.click(
    within(menu).getByRole('menuitem', { name: /Abrir em nova aba/i }),
  );

  await waitFor(() => {
    const wsTabs = within(
      screen.getByRole('tablist', { name: /Abas abertas/i }),
    ).getAllByRole('tab');
    expect(wsTabs).toHaveLength(2);
    expect(wsTabs[0]).toHaveTextContent('Equipamentos');
    expect(wsTabs[0]).toHaveAttribute('aria-selected', 'true');
    expect(wsTabs[1]).toHaveTextContent('AP-Norte');
    expect(wsTabs[1]).toHaveAttribute('aria-selected', 'false');
  });

  const ccrRow = (await screen.findByText(concentrator.name)).closest('tr')!;
  fireEvent.click(ccrRow, { ctrlKey: true });

  await waitFor(() => {
    const updated = within(
      screen.getByRole('tablist', { name: /Abas abertas/i }),
    ).getAllByRole('tab');
    expect(updated).toHaveLength(3);
    expect(updated[2]).toHaveTextContent(concentrator.name);
    expect(updated[2]).toHaveAttribute('aria-selected', 'false');
  });

  const apRowAgain = within(screen.getByRole('table'))
    .getByText('AP-Norte')
    .closest('tr')!;
  fireEvent.click(apRowAgain, { ctrlKey: true, shiftKey: true });
  await waitFor(() => {
    const updated = within(
      screen.getByRole('tablist', { name: /Abas abertas/i }),
    ).getAllByRole('tab');
    expect(updated).toHaveLength(4);
    expect(updated[3]).toHaveTextContent('AP-Norte');
    expect(updated[3]).toHaveAttribute('aria-selected', 'true');
  });
  expect(
    await screen.findByRole('heading', { name: /AP-Norte/i }),
  ).toBeVisible();
});

it('keeps an already opened session visible when its workspace route is restored', async () => {
  const nav = await openWorkspace();
  fireEvent.click(within(nav).getByRole('link', { name: /^PPP/i }));
  const entries = Array.from({ length: 6 }, (_, index) => {
    const login = 'Sessão ' + index;
    const session = { ...rows[0], login, row_id: 'row-' + index };
    return {
      id: login,
      kind: 'session',
      name: login,
      device_id: concentrator.id,
      concentrator: concentrator.name,
      observation_id: 'obs',
      state: 'ONLINE',
      session,
    };
  });
  vi.mocked(pppCatalogAPI.list).mockResolvedValue({
    code: 'OK',
    profile_id: 'company',
    activation_id: 'activation',
    data: { entries, total: entries.length },
  } as never);
  vi.mocked(pppoeAPI.list).mockImplementation(async (_p, _a, _d, _o, query) =>
    pp({
      rows: entries
        .filter((e) => e.name === query?.search)
        .map((e) => e.session),
      total: 1,
    }),
  );
  for (const entry of entries.slice(0, 5)) {
    const row = (await screen.findByText(entry.name)).closest('tr')!;
    fireEvent.click(row, { ctrlKey: true });
  }
  const tabs = within(screen.getByRole('tablist', { name: 'Abas abertas' }));
  const open = (login: string) =>
    fireEvent.click(tabs.getByRole('tab', { name: new RegExp(login) }));

  for (const entry of entries.slice(0, 5)) {
    open(entry.name);
    expect(
      within(await waitForSessionReady()).getByRole('heading', {
        name: entry.name,
      }),
    ).toBeVisible();
  }

  open('Sessões PPPoE');
  const next = (await screen.findByText(entries[5].name)).closest('tr')!;
  const lookup = vi.mocked(pppoeAPI.list);
  lookup.mockClear();
  fireEvent.click(next, { ctrlKey: true, shiftKey: true });
  expect(
    within(await waitForSessionReady()).getByRole('heading', {
      name: entries[5].name,
    }),
  ).toBeVisible();
  expect(
    lookup.mock.calls.filter((call) => call[4]?.search === entries[5].name),
  ).toHaveLength(1);

  const fetchBeforeReturn = lookup.getMockImplementation()!;
  // Retained sessions must be visible before the next read completes.
  vi.mocked(pppoeAPI.list).mockImplementation(() => new Promise(() => {}));
  open(entries[0].name);
  expect(screen.getByRole('heading', { name: entries[0].name })).toBeVisible();
  lookup.mockImplementation(fetchBeforeReturn);
  const closing = entries[0].name;
  const doc = screen.getByRole('heading', { name: closing }).ownerDocument;
  expect(fireEvent.keyDown(doc, { key: 'w', ctrlKey: true })).toBe(false);
  expect(tabs.queryByRole('tab', { name: new RegExp(closing) })).toBeNull();
  expect(
    screen.queryByRole('button', { name: 'Reabrir aba fechada' }),
  ).toBeNull();
  fireEvent.keyDown(doc, { key: 'T', ctrlKey: true, shiftKey: true });
  expect(
    within(await waitForSessionReady()).getByRole('heading', { name: closing }),
  ).toBeVisible();
});
