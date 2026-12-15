import { consoleAPI, type PingMeasurement } from '../../platform/wails/console';
import {
  sessionAccount as account,
  sessionEnlace,
  sessionDevice as device,
  sessionRows as rows,
  sessionPP as pp,
  sessionEquipment as equip,
} from '../../shared/testing/session-account-fixture';
import {
  sessionTable,
  sessionSearch,
} from '../../shared/testing/session-ready';
import { waitForSessionReady } from '../../shared/testing/session-ready';
import {
  act,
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
import type { PPResult } from '../../platform/wails/presentation';

import { RadioRoles } from '../../features/equipment/radio-contract';
import { link as syntheticLink } from '../../shared/testing/radio-test-fixtures';

vi.mock('../../platform/wails/console', () => ({
  consoleAPI: {
    openWindow: vi.fn(),
    waitWindow: vi.fn(),
    waitPingMeasurement: vi.fn(),
  },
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
beforeEach(() => {
  vi.resetAllMocks();
  vi.mocked(radioAPI.enlace).mockResolvedValue(sessionEnlace);
  vi.mocked(access.status).mockResolvedValue(account());
  vi.mocked(access.selectCompany).mockImplementation(async (id) => account(id));
  vi.mocked(access.getBrand).mockResolvedValue(account());
  vi.mocked(equipmentAPI.list).mockResolvedValue(equip);
  vi.mocked(equipmentAPI.get).mockResolvedValue(equip);
  vi.mocked(equipmentAPI.credentials).mockResolvedValue(equip);
  vi.mocked(pppoeAPI.current).mockResolvedValue(
    pp({
      current: {
        observation_id: 'obs',
        count: 2,
        context_omitted: true,
        provenance: { ended_at: '2026-11-06T00:00:00Z' },
        quality: { status: 'complete' },
      },
      total: 2,
    }),
  );
  vi.mocked(pppoeAPI.references).mockResolvedValue(
    pp({ references: [], total: 0 }),
  );
  vi.mocked(pppoeAPI.list).mockImplementation(
    async (_p, _a, _d, _o, _q, cursor) =>
      pp({
        rows: cursor ? [rows[1]] : [rows[0]],
        total: 51,
        next_cursor: cursor ? '' : 'next',
      }),
  );
  vi.mocked(pppoeAPI.detail).mockImplementation(async (_p, _a, _d, _o, row) =>
    pp({ rows: rows.filter((r) => r.row_id === row), total: 1 }),
  );
  vi.mocked(pppoeReadAPI.cancel).mockResolvedValue(pp());
  vi.mocked(pppoeDiagnosticAPI.current).mockResolvedValue(pp());
  vi.mocked(pppoeDiagnosticAPI.list).mockResolvedValue(pp());
  vi.mocked(pppoeReadAPI.cancelOperation).mockResolvedValue(pp());
  vi.mocked(radioAPI.link).mockResolvedValue({
    code: 'OK',
    profile_id: 'company',
    activation_id: 'activation',
    data: { total: 0, more: false, next_offset: 0 },
  });
});
async function openList() {
  render(<App />);
  fireEvent.doubleClick(await screen.findByText('Empresa um'));
  fireEvent.click(await screen.findByRole('link', { name: 'Equipamentos' }));
  fireEvent.doubleClick(
    await screen.findByRole('cell', { name: 'CCR fixture' }),
  );
  fireEvent.click(await screen.findByRole('tab', { name: /^PPP$/ }));
  await screen.findByRole('button', { name: /Detalhar primeiro/ });
}

it.each(['button', 'alt-left', 'backspace', 'mouse'])(
  'returns from the session with %s and preserves the list page and search',
  async (trigger) => {
    await openList();
    fireEvent.change(sessionSearch(), {
      target: { value: 'fixture' },
    });
    await waitFor(() =>
      expect(vi.mocked(pppoeAPI.list).mock.calls.at(-1)?.[4]?.search).toBe(
        'fixture',
      ),
    );
    fireEvent.click(sessionTable().getByRole('button', { name: 'Próxima' }));
    fireEvent.click(
      await screen.findByRole('button', { name: /Detalhar segundo/ }),
    );
    const session = await waitForSessionReady();
    expect(
      within(session).getByRole('heading', { name: 'segundo' }),
    ).toBeVisible();
    expect(
      screen.getByRole('main').ownerDocument.defaultView?.location.hash,
    ).toBe('#sessao/segundo');
    if (trigger === 'button')
      fireEvent.click(screen.getByRole('button', { name: 'Voltar' }));
    if (trigger === 'alt-left')
      fireEvent.keyDown(screen.getByRole('main').ownerDocument, {
        key: 'ArrowLeft',
        altKey: true,
      });
    if (trigger === 'backspace')
      fireEvent.keyDown(screen.getByRole('main').ownerDocument, {
        key: 'Backspace',
      });
    if (trigger === 'mouse')
      fireEvent.mouseDown(screen.getByRole('main').ownerDocument, {
        button: 3,
      });
    expect(
      await screen.findByRole('button', { name: /Detalhar segundo/ }),
    ).toBeVisible();
    await waitFor(() =>
      expect(
        screen.getByRole('button', { name: /Detalhar segundo/ }),
      ).toHaveFocus(),
    );
    expect(sessionSearch()).toHaveValue('fixture');
    expect(vi.mocked(pppoeAPI.list).mock.calls.at(-1)?.[5]).toBe('next');
  },
);

it('cancels a live observation on leaving and starts it again on return', async () => {
  vi.mocked(pppoeReadAPI.start).mockResolvedValue(
    pp({ job: { id: 'live-fixture', state: 'RUNNING', code: 'OK' }, total: 0 }),
  );
  vi.mocked(pppoeReadAPI.status).mockResolvedValue(
    pp({ job: { id: 'live-fixture', state: 'RUNNING', code: 'OK' }, total: 0 }),
  );
  await openFirstSession();
  fireEvent.click(screen.getByRole('tab', { name: 'Tráfego' }));
  await waitFor(() =>
    expect(
      vi
        .mocked(pppoeReadAPI.start)
        .mock.calls.filter((args) => args[4] === 'traffic'),
    ).toHaveLength(1),
  );
  await waitFor(() => expect(pppoeReadAPI.status).toHaveBeenCalled());
  fireEvent.click(screen.getByRole('button', { name: 'Voltar' }));
  await waitFor(() =>
    expect(pppoeReadAPI.cancel).toHaveBeenCalledWith(
      'company',
      'activation',
      'live-fixture',
    ),
  );
  fireEvent.click(
    await screen.findByRole('button', { name: /Detalhar primeiro/ }),
  );
  await screen.findByRole('heading', { name: 'primeiro' });
  fireEvent.click(screen.getByRole('tab', { name: 'Tráfego' }));
  await waitFor(() =>
    expect(
      vi
        .mocked(pppoeReadAPI.start)
        .mock.calls.filter((args) => args[4] === 'traffic'),
    ).toHaveLength(2),
  );
});

it('cancels live on a tab change and starts it on returning to traffic', async () => {
  vi.mocked(pppoeReadAPI.start).mockResolvedValue(
    pp({ job: { id: 'live-tab', state: 'RUNNING', code: 'OK' }, total: 0 }),
  );
  vi.mocked(pppoeReadAPI.status).mockResolvedValue(
    pp({ job: { id: 'live-tab', state: 'RUNNING', code: 'OK' }, total: 0 }),
  );
  await openFirstSession();
  const sessionTabs = () =>
    within(screen.getByRole('region', { name: 'Detalhes da sessão' }));
  fireEvent.click(sessionTabs().getByRole('tab', { name: 'Tráfego' }));
  await waitFor(() => expect(pppoeReadAPI.status).toHaveBeenCalled());
  fireEvent.click(sessionTabs().getByRole('tab', { name: 'Resumo' }));
  await waitFor(() =>
    expect(pppoeReadAPI.cancel).toHaveBeenCalledWith(
      'company',
      'activation',
      'live-tab',
    ),
  );
  fireEvent.click(sessionTabs().getByRole('tab', { name: 'Tráfego' }));
  await waitFor(() =>
    expect(
      vi
        .mocked(pppoeReadAPI.start)
        .mock.calls.filter((args) => args[4] === 'traffic'),
    ).toHaveLength(2),
  );
  expect(
    screen.queryByRole('button', { name: 'Ver ao vivo' }),
  ).not.toBeInTheDocument();
});

it('shows an offline session without initiating traffic', async () => {
  vi.mocked(pppoeAPI.detail).mockResolvedValueOnce(
    pp({ rows: [{ ...rows[0], state: 'OFFLINE' }], total: 1 }),
  );
  await openList();
  fireEvent.click(screen.getByRole('button', { name: /Detalhar primeiro/ }));
  const session = await waitForSessionReady();
  expect(
    within(session).getByText('Sem leitura: sessão OFFLINE'),
  ).toBeVisible();
  expect(
    within(session).queryByRole('button', { name: 'Ver ao vivo' }),
  ).not.toBeInTheDocument();
  expect(
    vi
      .mocked(pppoeReadAPI.start)
      .mock.calls.filter((args) => args[4] === 'traffic'),
  ).toHaveLength(0);
});

it('clears the visible session and its URL when changing company', async () => {
  vi.mocked(pppoeReadAPI.start).mockResolvedValue(
    pp({ job: { id: 'live-scope', state: 'RUNNING', code: 'OK' }, total: 0 }),
  );
  vi.mocked(pppoeReadAPI.status).mockResolvedValue(
    pp({ job: { id: 'live-scope', state: 'RUNNING', code: 'OK' }, total: 0 }),
  );
  await openFirstSession();
  await waitFor(() => expect(pppoeReadAPI.status).toHaveBeenCalled());
  fireEvent.click(screen.getByRole('link', { name: /Empresa um/ }));
  await waitFor(() =>
    expect(pppoeReadAPI.cancel).toHaveBeenCalledWith(
      'company',
      'activation',
      'live-scope',
    ),
  );
  expect(
    await screen.findByRole('heading', { name: 'Empresas' }),
  ).toBeVisible();
  fireEvent.doubleClick(screen.getByText('Empresa dois'));
  await waitFor(() => {
    expect(screen.getByRole('heading', { name: 'Visão geral' })).toBeVisible();
  });
  expect(
    screen.queryByRole('region', { name: 'Detalhes da sessão' }),
  ).not.toBeInTheDocument();
  expect(
    screen.getByRole('main').ownerDocument.defaultView?.location.hash,
  ).not.toContain('#sessao/');
});

it('shows saved history and its collection gap without inventing subscriber data', async () => {
  vi.mocked(pppoeAPI.history).mockResolvedValue(
    pp({
      total: 1,
      history: [
        {
          id: 1,
          kind: 'gap',
          device_id: device.id,
          login: '',
          connected_at: '2026-11-06T10:00:00Z',
          disconnected_at: '2026-11-06T10:10:00Z',
          reason: 'Lacuna de coleta',
          row: rows[0],
        },
      ],
    }),
  );
  await openFirstSession();
  fireEvent.click(screen.getByRole('tab', { name: 'Conexões' }));
  const table = await screen.findByRole('table', {
    name: 'Histórico de conexões',
  });
  const cells = within(table).getAllByRole('cell');
  expect(cells[3]).toHaveTextContent('Lacuna de coleta');
  expect(cells.slice(4).every((c) => c.textContent === '—')).toBe(true);
  expect(screen.getByRole('combobox', { name: 'Motivo' })).toBeVisible();
  expect(screen.getByRole('combobox', { name: 'Período' })).toHaveValue('30');
  expect(pppoeAPI.history).toHaveBeenCalledWith(
    'company',
    'activation',
    device.id,
    'primeiro',
    '',
    30,
    '',
  );
});

it('keeps link review and manual fields available in the session screen', async () => {
  vi.mocked(radioAPI.link).mockResolvedValue({
    code: 'OK',
    profile_id: 'company',
    activation_id: 'activation',
    data: { link: syntheticLink, total: 0, more: false, next_offset: 0 },
  });
  await openList();
  const cpe = {
    ...device,
    id: syntheticLink.cpe_id,
    role: RadioRoles.cpe,
    name: 'CPE fixture',
  };
  const ap = {
    ...device,
    id: syntheticLink.ap_id,
    role: RadioRoles.ap,
    name: 'AP fixture',
  };
  vi.mocked(equipmentAPI.list).mockResolvedValue({
    ...equip,
    data: { ...equip.data, devices: [cpe, ap] },
  });
  fireEvent.click(screen.getByRole('button', { name: /Detalhar primeiro/ }));
  await waitForSessionReady();
  expect(screen.getByRole('heading', { name: 'primeiro' })).toBeVisible();
  fireEvent.click(screen.getByRole('tab', { name: 'Enlace' }));
  fireEvent.click(screen.getByText('Vínculo manual (casos especiais)'));
  fireEvent.click(
    await screen.findByRole('button', { name: 'Revisar vínculo' }),
  );
  expect(await screen.findByLabelText('CPE')).toBeInTheDocument();
  expect(screen.getByLabelText('AP')).toBeInTheDocument();
  expect(screen.getByLabelText('MAC wireless da CPE')).toBeInTheDocument();
  expect(screen.getByLabelText('Interface do AP')).toBeInTheDocument();
  expect(screen.getByLabelText('BSSID do AP')).toBeInTheDocument();
  await screen.findByRole('option', { name: /CPE fixture/ });
  await screen.findByRole('option', { name: /AP fixture/ });
  fireEvent.change(screen.getByLabelText('CPE do vínculo'), {
    target: { value: syntheticLink.cpe_id },
  });
  fireEvent.change(screen.getByLabelText('AP do vínculo'), {
    target: { value: syntheticLink.ap_id },
  });
  expect(screen.getByLabelText('CPE do vínculo')).toHaveValue(
    syntheticLink.cpe_id,
  );
  expect(screen.getByLabelText('AP do vínculo')).toHaveValue(
    syntheticLink.ap_id,
  );
  fireEvent.change(screen.getByLabelText('MAC wireless da CPE'), {
    target: { value: '02:00:00:00:10:04' },
  });
  expect(screen.getByLabelText('MAC wireless da CPE')).toHaveValue(
    '02:00:00:00:10:04',
  );
  fireEvent.click(screen.getByRole('button', { name: 'Cancelar' }));
  expect(
    screen.queryByRole('button', { name: 'Confirmar vínculo' }),
  ).not.toBeInTheDocument();
  expect(screen.getByRole('button', { name: 'Atualizar' })).toBeEnabled();
});

it('pages the AP index for the exact session without a new remote read', async () => {
  const index = {
    observed_at: '2026-11-06T00:00:00Z',
    complete: true,
    targets: Object.fromEntries(
      Array.from({ length: 51 }, (_, i) => [`ap-${i}`, 'OK']),
    ),
    labels: Object.fromEntries(
      Array.from({ length: 51 }, (_, i) => [`ap-${i}`, `AP sintético ${i}`]),
    ),
    total: 51,
    offset: 0,
    next_offset: 8,
    more: true,
  };
  const reply = {
    code: 'OK',
    profile_id: 'company',
    activation_id: 'activation',
    data: { index, total: 51, more: true, next_offset: 8 },
  };
  vi.mocked(radioAPI.link).mockResolvedValue(reply);
  vi.mocked(radioAPI.indexPage).mockResolvedValue({
    ...reply,
    data: { ...reply.data, index: { ...index, offset: 8, more: false } },
  });
  await openFirstSession();
  fireEvent.click(screen.getByRole('tab', { name: 'Enlace' }));
  fireEvent.click(screen.getByText('Vínculo manual (casos especiais)'));
  await screen.findByRole('group', { name: 'Tabela de AP' });
  const table = within(screen.getByRole('group', { name: 'Tabela de AP' }));
  fireEvent.change(
    table.getByRole('textbox', { name: 'Buscar em todas as colunas' }),
    { target: { value: 'AP sintético 50' } },
  );
  expect(
    await table.findByRole('cell', { name: 'AP sintético 50' }),
  ).toBeVisible();
  expect(radioAPI.indexPage).not.toHaveBeenCalled();
});

it('runs ping only for the selected session from the information tab', async () => {
  vi.mocked(consoleAPI.openWindow).mockResolvedValue({
    code: 'OK',
    id: 'ping-window',
  });
  vi.mocked(consoleAPI.waitWindow).mockResolvedValue(undefined);
  const session = await openFirstSession();
  fireEvent.click(within(session).getByRole('tab', { name: 'Resumo' }));
  const ping = await screen.findByRole('button', {
    name: 'Ping pelo concentrador',
  });
  await waitFor(() => expect(ping).toBeEnabled());
  fireEvent.click(ping);
  await waitFor(() =>
    expect(consoleAPI.openWindow).toHaveBeenCalledWith(
      'company',
      'activation',
      expect.objectContaining({
        device: 'ccr-fixture',
        ping: expect.objectContaining({
          device: 'ccr-fixture',
          revision: 1,
          observation: 'obs',
          row: 'row-0',
        }),
      }),
    ),
  );
  expect(pppoeDiagnosticAPI.ping).not.toHaveBeenCalled();
  await waitFor(() =>
    expect(consoleAPI.waitWindow).toHaveBeenCalledWith('ping-window'),
  );
});

it('shows the selected concentrator ping replies and loss in the summary', async () => {
  let receive: (value: PingMeasurement | null) => void = () => {};
  vi.mocked(consoleAPI.waitPingMeasurement).mockImplementation(
    () =>
      new Promise((resolve) => {
        receive = resolve;
      }),
  );
  vi.mocked(consoleAPI.openWindow).mockResolvedValue({
    code: 'OK',
    id: 'summary-ping',
  });
  vi.mocked(consoleAPI.waitWindow).mockResolvedValue(undefined);
  const session = await openFirstSession();
  fireEvent.click(within(session).getByRole('tab', { name: 'Resumo' }));
  const ping = await screen.findByRole('button', {
    name: 'Ping pelo concentrador',
  });
  await waitFor(() => expect(ping).toBeEnabled());
  fireEvent.click(ping);
  await waitFor(() =>
    expect(consoleAPI.waitPingMeasurement).toHaveBeenCalledWith(
      'summary-ping',
      0,
    ),
  );
  expect(screen.getByText('Aguardando resposta do ping…')).toBeVisible();
  await act(async () =>
    receive({ version: 1, code: 'COLLECTOR_UNAVAILABLE', loss_percent: 0 }),
  );
  expect(screen.getByText('Coletor sem resposta.')).toBeVisible();
  await act(async () =>
    receive({ version: 2, average_ns: 7e6, loss_percent: 0 }),
  );
  expect(screen.getByText('7 ms · 0 %')).toBeVisible();
  expect(consoleAPI.waitPingMeasurement).toHaveBeenLastCalledWith(
    'summary-ping',
    2,
  );
  await act(async () =>
    receive({ version: 3, average_ns: 8e6, loss_percent: 25 }),
  );
  expect(screen.getByText('8 ms · 25 %')).toBeVisible();
  await act(async () => receive(null));
  expect(consoleAPI.waitWindow).toHaveBeenCalledWith('summary-ping');
  expect(screen.getByText('8 ms · 25 %')).toBeVisible();
});

it('opens the loading session immediately from the list and reads the detail only once', async () => {
  let finish: (result: PPResult) => void = () => {};
  vi.mocked(pppoeAPI.detail).mockImplementationOnce(
    () =>
      new Promise((resolve) => {
        finish = resolve;
      }),
  );
  await openList();
  fireEvent.click(screen.getByRole('button', { name: /Detalhar primeiro/ }));
  expect(screen.getByText('Carregando sessão…')).toHaveClass('spin');
  const session = screen.getByRole('region', { name: 'Detalhes da sessão' });
  expect(session.querySelectorAll('.skel')).toHaveLength(6);
  await waitFor(() => expect(pppoeAPI.detail).toHaveBeenCalledTimes(1));
  finish(pp({ rows: [rows[0]], total: 1 }));
  await waitFor(() =>
    expect(screen.queryByText('Carregando sessão…')).not.toBeInTheDocument(),
  );
  expect(screen.getByRole('heading', { name: 'primeiro' })).toBeVisible();
});

async function openFirstSession() {
  await openList();
  fireEvent.click(screen.getByRole('button', { name: /Detalhar primeiro/ }));
  await screen.findByRole('heading', { name: 'primeiro' });
  return waitForSessionReady();
}
