import { ConsoleWorkspaceContext } from '../../features/terminal/console-context';
import { RadioModes } from '../../features/equipment/radio-contract';
import type { PPRow } from '../../platform/wails/presentation';
import { createRef, useState } from 'react';
import {
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from '@testing-library/react';
import { beforeEach, expect, it, vi } from 'vitest';
import { PPPoESessionDetail } from '../../features/pppoe/pppoe-session-screen';
import {
  deviceLogAPI,
  eventsAPI,
  pppoeAPI,
  pppoeDiagnosticAPI,
  pppoeReadAPI,
  radioAPI,
} from '../../platform/wails/presentation';
import type { Device } from '../../features/equipment/equipment-api';
import type { SessionDetailTab } from '../../shared/session-detail-tabs';
import type { PPObservation } from '../../platform/wails/pppoe-types';

vi.mock('../../platform/wails/presentation', async (importOriginal) =>
  (await import('../../shared/testing/presentation-mock')).presentationMock(
    {},
    Object.fromEntries(
      Object.entries(
        await importOriginal<Record<string, Record<string, unknown>>>(),
      ).filter(
        ([name]) =>
          ![
            'deviceLogAPI',
            'eventsAPI',
            'pppoeAPI',
            'pppoeDiagnosticAPI',
            'pppoeReadAPI',
            'radioAPI',
          ].includes(name),
      ),
    ),
  ),
);
const response = <T extends object>(data?: T) => ({
  code: 'OK',
  profile_id: 'company',
  activation_id: 'active',
  data: { total: 0, ...data } as { total: number } & T,
});
const device = {
  id: 'router-fixture',
  name: 'Concentrador sintético',
  revision: 1,
  active: true,
  fingerprint: 'pinned',
} as Device;
const selected = {
  row_id: 'row-fixture',
  login: 'usuario sintético',
  state: 'ONLINE',
  address: '192.0.2.10',
  uptime: { known: true, min: 1, max: 1 },
} as PPRow;
const current = {
  observation_id: 'obs-fixture',
  provenance: { ended_at: '2026-11-06T00:00:00Z' },
  context_omitted: true,
} as PPObservation;
const consoleActions = { pick: vi.fn(), terminal: vi.fn(), ping: vi.fn() };
function Information({ blocked = false }: { blocked?: boolean } = {}) {
  const [tab, setTab] = useState<SessionDetailTab>('information');
  return (
    <ConsoleWorkspaceContext.Provider value={consoleActions}>
      <PPPoESessionDetail
        selected={{ ...selected, blocked }}
        current={current}
        detailHeadingRef={createRef()}
        detailTab={tab}
        setDetailTab={setTab}
        profile="company"
        activation="active"
        device={device}
        disabled={false}
        detailIntentRef={{ current: 0 }}
        detailTriggerRef={{ current: null }}
        select={() => {}}
        back={() => {}}
      />
    </ConsoleWorkspaceContext.Provider>
  );
}
const renderInformation = () => render(<Information />);
beforeEach(() => {
  vi.resetAllMocks();
  vi.mocked(eventsAPI.list).mockResolvedValue(response({ rows: [] }));
  vi.mocked(deviceLogAPI.list).mockResolvedValue(
    response({ rows: [], total: 0 }) as never,
  );
  vi.mocked(pppoeAPI.history).mockResolvedValue(
    response({ history: [], total: 0 }) as never,
  );
  vi.mocked(radioAPI.link).mockResolvedValue(response() as never);
  vi.mocked(pppoeDiagnosticAPI.current).mockResolvedValue(response() as never);
  vi.mocked(pppoeDiagnosticAPI.list).mockResolvedValue(response() as never);
  vi.mocked(pppoeDiagnosticAPI.cancel).mockResolvedValue(response() as never);
  vi.mocked(pppoeReadAPI.cancel).mockResolvedValue(response() as never);
  vi.mocked(pppoeReadAPI.cancelOperation).mockResolvedValue(
    response() as never,
  );
});

it('expands the original concentrator message for a rejected login', async () => {
  const stamp = '2026-11-18T19:49:02Z';
  vi.mocked(deviceLogAPI.list).mockResolvedValue(
    response({
      at: stamp,
      total: 1,
      rows: [
        {
          device: device.name,
          device_id: device.id,
          at: stamp,
          last_at: stamp,
          topics: 'pppoe,ppp,error',
          category: 'ppp',
          severity: 'error',
          repeat: 1,
          message: `<${selected.login}>: authentication failed`,
          event: '',
        },
      ],
    }),
  );
  renderInformation();
  fireEvent.click(screen.getByRole('tab', { name: 'Histórico' }));
  const table = within(
    await screen.findByRole('table', { name: 'Histórico deste login' }),
  );
  expect(table.getByRole('cell', { name: 'Senha recusada' })).toHaveClass(
    'st-off',
  );
  fireEvent.click(table.getByText('Linhas do roteador (1)'));
  expect(
    table.getByText(`<${selected.login}>: authentication failed`),
  ).toBeVisible();
  expect(table.getByRole('cell', { name: 'Log PPP' })).toBeVisible();
  expect(screen.getByRole('combobox', { name: 'Período' })).toHaveValue('7');
  expect(deviceLogAPI.list).toHaveBeenCalledWith(
    'company',
    'active',
    expect.objectContaining({
      device_id: device.id,
      login: selected.login,
      limit: 100,
    }),
  );
});

it('reopens stored ping and routes the exact live session through the terminal', async () => {
  vi.mocked(pppoeDiagnosticAPI.current).mockResolvedValue(
    response({
      diagnostic: {
        diagnostic_id: 'diag-ping',
        source_observation: 'obs-fixture',
        source_row: 'row-fixture',
        provenance: { ended_at: '2026-11-06T00:00:00Z' },
      },
    }) as never,
  );
  renderInformation();
  fireEvent.click(
    await screen.findByRole('button', { name: 'Reabrir sondagem armazenada' }),
  );
  await waitFor(() =>
    expect(pppoeDiagnosticAPI.current).toHaveBeenCalledTimes(2),
  );
  fireEvent.click(
    screen.getByRole('button', { name: 'Ping pelo concentrador' }),
  );
  await waitFor(() => expect(consoleActions.ping).toHaveBeenCalledTimes(1));
  const [pingReq, pingFallback] = consoleActions.ping.mock.calls[0];
  expect(pingReq).toEqual(
    expect.objectContaining({
      address: '192.0.2.10',
      target: expect.objectContaining({
        device: 'router-fixture',
        revision: 1,
        observation: 'obs-fixture',
        row: 'row-fixture',
      }),
    }),
  );
  expect(typeof pingFallback).toBe('function');
  expect(pppoeDiagnosticAPI.ping).not.toHaveBeenCalled();
});

it('loads PPP log table automatically and starts secret evidence from the session screen', async () => {
  vi.mocked(pppoeReadAPI.start).mockImplementation(
    async (...args) =>
      response({
        job: { id: `job-${args[4]}`, state: 'RUNNING', code: 'OK' },
      }) as never,
  );
  vi.mocked(pppoeReadAPI.status).mockImplementation(
    async (_p, _a, id) =>
      response({ job: { id, state: 'RUNNING', code: 'OK' } }) as never,
  );
  renderInformation();
  await waitFor(() =>
    expect(deviceLogAPI.list).toHaveBeenCalledWith('company', 'active', {
      device_id: 'router-fixture',
      category: 'ppp',
      login: 'usuario sintético',
      period: '7d',
      offset: 0,
      limit: 4,
    }),
  );
  expect(
    screen.queryByRole('button', { name: 'Log PPP' }),
  ).not.toBeInTheDocument();
  fireEvent.click(screen.getByRole('tab', { name: 'Cadastro' }));
  fireEvent.click(
    screen.getByRole('button', { name: 'Ver evidência do secret' }),
  );
  await waitFor(() =>
    expect(
      vi
        .mocked(pppoeReadAPI.start)
        .mock.calls.filter((args) => args[4] !== RadioModes.live),
    ).toHaveLength(1),
  );
  const calls = vi
    .mocked(pppoeReadAPI.start)
    .mock.calls.filter((args) => args[4] !== RadioModes.live);
  expect(calls.map((args) => args.slice(4, 8))).toEqual([
    ['secret', 'obs-fixture', ['row-fixture'], 1],
  ]);
});

it('keeps the blocked badge across tabs and shows the warning above live traffic', async () => {
  render(<Information blocked />);
  expect(
    screen.getByText('Bloqueado', { selector: '.meta .st-aviso' }),
  ).toBeVisible();
  fireEvent.click(screen.getByRole('tab', { name: 'Tráfego' }));
  expect(
    screen.getByText('Bloqueado', { selector: '.meta .st-aviso' }),
  ).toBeVisible();
  expect(screen.getByText('Cliente bloqueado')).toBeVisible();
  expect(screen.queryByRole('button', { name: 'Parar' })).toBeNull();
});
