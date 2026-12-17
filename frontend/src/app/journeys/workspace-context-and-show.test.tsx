import {
  act,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import App from '../App';
import { aiDiagAPI } from '../../platform/wails/aidiag';
import {
  parseWorkspaceRoute,
  formatWorkspaceRoute,
  workspaceRouteLabel,
} from '../workspace-route';
import {
  workspaceAPI,
  access,
  deviceLogAPI,
  equipmentAPI,
  eventsAPI,
  pppoeAPI,
  radioAPI,
} from '../../platform/wails/presentation';
import { collectorAPI } from '../../platform/wails/collector';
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
import type { Device } from '../../features/equipment/equipment-api';

vi.mock('../../platform/wails/console', () => ({
  consoleAPI: { openWindow: vi.fn(), waitWindow: vi.fn() },
}));
vi.mock('../../features/terminal/console-emulator', () => ({
  createEmulator: () => ({
    emulator: { write: vi.fn(), writeln: vi.fn() },
    dispose: vi.fn(),
  }),
}));
vi.mock('../../platform/wails/presentation', async (importOriginal) => ({
  workspaceAPI: { openWindow: vi.fn(), setWindowTitle: vi.fn() },
  ...(await import('../../shared/testing/presentation-mock')).presentationMock(
    {},
    Object.fromEntries(
      Object.entries(
        await importOriginal<Record<string, Record<string, unknown>>>(),
      ).filter(
        ([name]) =>
          ![
            'access',
            'deviceLogAPI',
            'equipmentAPI',
            'eventsAPI',
            'pppoeAPI',
            'radioAPI',
          ].includes(name),
      ),
    ),
  ),
}));

const now = new Date().toISOString();
const pulse = { state: 'ONLINE', since: now, checked_at: now, last_reply: now };
const groups = [
  { id: 'g-borda', parent_id: '', name: 'Borda' },
  { id: 'g-norte', parent_id: 'g-borda', name: 'Subgrupo Norte' },
];
const devices: Device[] = [
  { ...concentrator, group_id: 'g-borda', group_path: 'Borda' } as Device,
  {
    id: 'ap-1',
    name: 'AP-NORTE',
    role: RadioRoles.ap,
    address: '192.0.2.20',
    port: 22,
    transport: RadioTransports.ssh,
    active: true,
    revision: 1,
    fingerprint: 'pinned',
    group_id: 'g-norte',
    group_path: 'Borda › Subgrupo Norte',
    pulse,
  } as Device,
  {
    id: 'sw-none',
    name: 'SW-SOLTO',
    role: 'switch',
    address: '192.0.2.50',
    port: 22,
    transport: RadioTransports.ssh,
    active: true,
    revision: 1,
    group_id: '',
    pulse: { state: 'OFFLINE', since: now, checked_at: now, last_reply: '' },
  } as Device,
];

function mockBasics() {
  vi.resetAllMocks();
  vi.spyOn(workspaceAPI, 'openWindow').mockResolvedValue('OK');
  localStorage.clear();
  vi.mocked(access.status).mockResolvedValue(account());
  vi.mocked(access.selectCompany).mockImplementation(async (id) => account(id));
  vi.mocked(access.getBrand).mockResolvedValue(account());
  vi.mocked(equipmentAPI.list).mockResolvedValue({
    code: 'OK',
    profile_id: 'company',
    activation_id: 'activation',
    data: {
      devices,
      groups,
      models: [],
      credentials: [],
      total_devices: devices.length,
      vault_available: true,
    },
  } as never);
  vi.mocked(equipmentAPI.credentials).mockResolvedValue({
    code: 'OK',
    profile_id: 'company',
    activation_id: 'activation',
    data: { devices, groups, credentials: [], vault_available: true },
  } as never);
  vi.mocked(equipmentAPI.get).mockImplementation(async (_p, _a, id) => {
    const dev = devices.find((d) => d.id === id) || devices[0];
    return {
      code: 'OK',
      profile_id: 'company',
      activation_id: 'activation',
      data: {
        device: dev,
        devices,
        groups,
        credentials: [],
        vault_available: true,
      },
    } as never;
  });
  vi.mocked(radioAPI.enlace).mockResolvedValue(sessionEnlace);
  vi.mocked(radioAPI.current).mockResolvedValue({
    code: 'OK',
    profile_id: 'company',
    activation_id: 'activation',
    data: { total: 0, more: false, next_offset: 0 },
  } as never);
  vi.mocked(pppoeAPI.current).mockResolvedValue(
    pp({
      current: {
        observation_id: 'obs',
        count: 1,
        context_omitted: false,
        provenance: { ended_at: now },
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
  vi.mocked(eventsAPI.list).mockResolvedValue({
    code: 'OK',
    profile_id: 'company',
    activation_id: 'activation',
    data: { rows: [], total: 0 },
  });
  vi.spyOn(collectorAPI, 'health').mockResolvedValue({
    code: 'OK',
    health: {
      measured_at: now,
      ping_24h: { expected: 10, found: 10, successes: 10, gaps: 0 },
      metric_24h: { expected: 10, found: 10, successes: 10, gaps: 0 },
      explained_gaps: 0,
      failing_count: 0,
      no_access_count: 0,
      offline_count: 0,
      queue_pending: 0,
      slowest_ms: 100,
      slowest_device: '',
      server: {
        cpu_percent: 10,
        memory_bytes: 1024,
        db_bytes: 1024,
        disk_free_bytes: 1024000,
      },
      devices: [],
    },
  });
}

function testRoutePreservation() {
  const devRoute = formatWorkspaceRoute({
    route: 'equipment',
    deviceId: 'dev-1',
    sheetTab: 'Monitoramento',
    sheetSubTab: 'Disponibilidade',
  });
  expect(devRoute).toBe('ficha/dev-1?aba=Monitoramento&sub=Disponibilidade');
  expect(parseWorkspaceRoute(devRoute)).toMatchObject({
    page: 'equipment',
    deviceId: 'dev-1',
    sheetTab: 'Monitoramento',
    sheetSubTab: 'Disponibilidade',
  });
  expect(workspaceRouteLabel(devRoute, { 'dev-1': 'Conc-Borda-01' })).toBe(
    'Conc-Borda-01 · Disponibilidade',
  );
  const sessRoute = formatWorkspaceRoute({
    route: 'sessao',
    sessionLogin: 'cli-01',
    sessionDevice: 'dev-1',
    sessionObservation: 'obs-1',
    sessionTab: 'traffic',
  });
  expect(parseWorkspaceRoute(sessRoute).session).toMatchObject({
    login: 'cli-01',
    device: 'dev-1',
    observation: 'obs-1',
    tab: 'traffic',
  });
  expect(workspaceRouteLabel(sessRoute, {})).toBe('cli-01 · Tráfego');
}

async function testContextMenus() {
  render(<App />);
  fireEvent.doubleClick(await screen.findByText('Empresa um'));
  const nav = await screen.findByRole('navigation', { name: 'Menu' });
  fireEvent.click(within(nav).getByRole('link', { name: 'Equipamentos' }));
  const row = (await screen.findByText('AP-NORTE')).closest('tr')!;
  fireEvent.contextMenu(row);

  const menu = await screen.findByRole('menu');
  fireEvent.click(
    within(menu).getByRole('menuitem', { name: /Abrir na aba/i }),
  );
  const submenu = await screen.findByRole('menu', { name: 'Abrir na aba' });
  fireEvent.click(within(submenu).getByRole('menuitem', { name: 'Sistema' }));

  await waitFor(() =>
    expect(screen.getByRole('heading', { name: 'AP-NORTE' })).toBeVisible(),
  );
  expect(screen.getByRole('tab', { name: 'Sistema' })).toHaveAttribute(
    'aria-selected',
    'true',
  );

  fireEvent.contextMenu(screen.getByRole('tab', { name: 'Monitoramento' }));
  const tabMenu = await screen.findByRole('menu');
  expect(
    within(tabMenu).getByRole('menuitem', { name: /Abrir em nova aba/i }),
  ).toBeVisible();
  fireEvent.click(
    within(tabMenu).getByRole('menuitem', { name: /Perguntar à IA sobre/i }),
  );
  expect(workspaceAPI.openWindow).toHaveBeenCalledWith('ia/AP-NORTE');
  expect(screen.getByRole('heading', { name: 'AP-NORTE' })).toBeVisible();
  expect(screen.getByRole('tab', { name: 'Sistema' })).toHaveAttribute(
    'aria-selected',
    'true',
  );

  const currentNav = screen.getByRole('navigation', { name: 'Menu' });
  fireEvent.contextMenu(
    within(currentNav).getByRole('link', { name: 'Eventos' }),
  );
  const sideMenu = await screen.findByRole('menu');
  fireEvent.click(
    within(sideMenu).getByRole('menuitem', { name: /Abrir em nova aba/i }),
  );
  await waitFor(() => {
    const tabs = within(
      screen.getByRole('tablist', { name: /Abas abertas/i }),
    ).getAllByRole('tab');
    expect(tabs.some((t) => /Eventos/.test(t.textContent || ''))).toBe(true);
  });
}

async function testBackgroundPreloadNoPolling() {
  vi.useFakeTimers({ shouldAdvanceTime: true });
  try {
    render(<App />);
    fireEvent.doubleClick(await screen.findByText('Empresa um'));
    const nav = await screen.findByRole('navigation', { name: 'Menu' });
    fireEvent.click(within(nav).getByRole('link', { name: 'Equipamentos' }));
    await screen.findByText('AP-NORTE');

    const ccrRow = (await screen.findByText(concentrator.name)).closest('tr')!;
    fireEvent.contextMenu(ccrRow);
    const menu = await screen.findByRole('menu');
    fireEvent.click(
      within(menu).getByRole('menuitem', { name: /Abrir na aba/i }),
    );
    const sub = await screen.findByRole('menu', { name: 'Abrir na aba' });
    fireEvent.click(within(sub).getByRole('menuitem', { name: 'Log' }), {
      ctrlKey: true,
    });

    await act(async () => {
      await vi.advanceTimersByTimeAsync(200);
    });
    const callsAfterOpen = vi.mocked(deviceLogAPI.list).mock.calls.length;
    expect(callsAfterOpen).toBeGreaterThanOrEqual(1);

    await act(async () => {
      await vi.advanceTimersByTimeAsync(30_000);
    });
    expect(vi.mocked(deviceLogAPI.list).mock.calls.length).toBe(callsAfterOpen);
  } finally {
    vi.useRealTimers();
  }
}

async function testGroupedEquipmentMode() {
  const manyGroups = Array.from({ length: 20 }, (_, i) => ({
    id: `grp-${i}`,
    parent_id: '',
    name: `Grupo ${String(i + 1).padStart(2, '0')}`,
  }));
  const manyDevices = Array.from({ length: 150 }, (_, i) => ({
    id: `dev-${i}`,
    name: `EQ-${String(i + 1).padStart(3, '0')}`,
    role: RadioRoles.ap,
    address: `192.0.2.${(i % 200) + 10}`,
    port: 22,
    transport: RadioTransports.ssh,
    active: true,
    revision: 1,
    group_id: manyGroups[i % 20].id,
    group_path: manyGroups[i % 20].name,
    pulse,
  })) as Device[];
  vi.mocked(equipmentAPI.list).mockResolvedValue({
    code: 'OK',
    profile_id: 'company',
    activation_id: 'activation',
    data: {
      devices: [...manyDevices, devices[2]],
      groups: manyGroups,
      models: [],
      credentials: [],
      total_devices: manyDevices.length + 1,
      vault_available: true,
    },
  } as never);

  const view = render(<App />);
  fireEvent.doubleClick(await screen.findByText('Empresa um'));
  const nav = await screen.findByRole('navigation', { name: 'Menu' });
  fireEvent.click(within(nav).getByRole('link', { name: 'Equipamentos' }));
  await screen.findByText('EQ-001');

  const start = performance.now();
  fireEvent.click(screen.getByRole('button', { name: 'Por grupo' }));
  await screen.findByRole('heading', { level: 3, name: /Sem grupo/i });
  expect(performance.now() - start).toBeLessThan(3000);

  const groupHeadings = screen
    .getAllByRole('heading', { level: 3 })
    .map((h) => h.textContent || '');
  expect(groupHeadings.at(-1)).toMatch(/^Sem grupo/);
  expect(groupHeadings[0]).toMatch(/Grupo 01/);
  expect(
    screen.queryByRole('columnheader', { name: 'Grupo' }),
  ).not.toBeInTheDocument();

  view.unmount();
  render(<App />);
  fireEvent.doubleClick(await screen.findByText('Empresa um'));
  const nav2 = await screen.findByRole('navigation', { name: 'Menu' });
  fireEvent.click(within(nav2).getByRole('link', { name: 'Equipamentos' }));
  expect(
    await screen.findByRole('heading', { level: 3, name: /Sem grupo/i }),
  ).toBeVisible();
}

describe('Workspace route, background tabs, context menus and groups', () => {
  beforeEach(mockBasics);

  it('loads the selected login in the secondary window question form', async () => {
    vi.spyOn(workspaceAPI, 'setWindowTitle').mockResolvedValue();
    vi.spyOn(aiDiagAPI, 'status').mockResolvedValue({
      code: 'OK',
      clis: [
        { id: 'claude', name: 'Claude', status: 'logado', available: true },
      ],
      settings: {
        default: 'claude',
        timeout_sec: 120,
        providers: {
          claude: {
            provider: 'claude',
            model: 'sonnet',
            effort: 'medium',
            tested_at: '',
            test_ms: 30,
          },
        },
      },
    });
    vi.spyOn(aiDiagAPI, 'history').mockResolvedValue({ code: 'OK', items: [] });
    const original = location.href;
    history.replaceState(null, '', '#win:ia/primeiro%40teste');
    try {
      render(<App />);
      const question = await screen.findByRole('textbox', { name: 'Pergunta' });
      expect(question).toHaveValue(
        'O que aconteceu com primeiro@teste nas últimas 24 h?',
      );
      expect(
        screen.getByText('primeiro@teste').parentElement,
      ).toHaveTextContent('Sobre: primeiro@teste');
    } finally {
      history.replaceState(null, '', original);
    }
  });

  it('opens a login question in a separate window and keeps the session list', async () => {
    render(<App />);
    fireEvent.doubleClick(await screen.findByText('Empresa um'));
    fireEvent.click(await screen.findByRole('link', { name: 'Equipamentos' }));
    fireEvent.doubleClick(
      await screen.findByRole('cell', { name: concentrator.name }),
    );
    fireEvent.click(await screen.findByRole('tab', { name: 'PPP' }));
    const row = (
      await screen.findByRole('button', { name: /Detalhar primeiro/ })
    ).closest('tr')!;
    fireEvent.contextMenu(row);
    fireEvent.click(
      await screen.findByRole('menuitem', {
        name: /Analisar com a IA/,
      }),
    );
    expect(workspaceAPI.openWindow).toHaveBeenCalledWith('ia/primeiro');
    expect(row).toBeVisible();
    expect(parseWorkspaceRoute('ia/primeiro')).toMatchObject({
      page: 'ai',
      aiScope: 'primeiro',
    });
  });

  it('preserves aba and sub in workspace routes', testRoutePreservation);
  it('opens sidebar, tab, sub-tab and device context menus', testContextMenus);
  it(
    'preloads a background tab once without polling',
    testBackgroundPreloadNoPolling,
  );
  it(
    'toggles Equipamentos between Uma tabela and Por grupo',
    testGroupedEquipmentMode,
  );
});
it.each(['history', 'log', 'events', 'Log PPP', 'Conexões', 'Eventos'])(
  'routes saved tab %s to history',
  (tab) => {
    expect(
      parseWorkspaceRoute('sessao/alice?aba=' + encodeURIComponent(tab)).session
        ?.tab,
    ).toBe('history');
  },
);
