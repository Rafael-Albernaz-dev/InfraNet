import {
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from '@testing-library/react';
import { beforeEach, expect, it, vi } from 'vitest';
import { PPPHistoryPanel } from './ppp-history-panel';
import {
  pppCatalogAPI,
  pppoeAPI,
  type PPResult,
} from '../../platform/wails/presentation';
import type { Device } from '../equipment/equipment-api';
import { SessionRoute } from '../equipment/session-navigation';

vi.mock('../../platform/wails/presentation', async () =>
  (await import('../../shared/testing/presentation-mock')).presentationMock(),
);

const devices = [
  {
    id: 'ccr1',
    name: 'CCR-CENTRO',
    role: 'concentrator',
    active: true,
    revision: 1,
  },
] as Device[];

function historyResult(dropsToday = 4): { hist: PPResult; sum: PPResult } {
  return {
    hist: {
      code: 'OK',
      profile_id: 'p',
      activation_id: 'a',
      data: {
        total: 1,
        history: [
          {
            id: 11,
            kind: 'drop',
            device_id: 'ccr1',
            login: 'cliente-01',
            connected_at: '2026-11-20T10:00:00Z',
            disconnected_at: '2026-11-20T11:30:00Z',
            reason: 'peer-request',
            row: {
              row_id: 'r-11',
              remote_id: '*1',
              session_id: 's-11',
              login: 'cliente-01',
              client: 'Maria Silva',
              address: '10.0.0.11',
              caller_id: '02:00:00:00:00:11',
              uptime: { known: true, min: 10e9, max: 10e9 },
              duplicates: 1,
              context: { association: 'secret', service: 'PPPoE-Fibra' },
            },
          },
        ],
      },
    },
    sum: {
      code: 'OK',
      profile_id: 'p',
      activation_id: 'a',
      data: {
        total: 0,
        summary: {
          online: 10,
          offline: 1,
          drops_today: dropsToday,
          plans: 1,
          servers: 1,
          invalid_servers: 0,
          falling_servers: 0,
          unlinked_servers: 0,
        },
      },
    },
  };
}

beforeEach(() => {
  vi.clearAllMocks();
});

it('loads drops today, changes Período to 7 dias calling pppoe.session-history, and opens session on click', async () => {
  const { hist, sum } = historyResult(4);
  vi.mocked(pppoeAPI.history).mockResolvedValue(hist);
  vi.mocked(pppCatalogAPI.summary).mockResolvedValue(sum);
  const open = vi.fn();

  render(
    <SessionRoute.Provider
      value={{
        active: false,
        target: undefined,
        open,
        back: () => {},
        leave: () => {},
      }}
    >
      <PPPHistoryPanel profile="p" activation="a" devices={devices} active />
    </SessionRoute.Provider>,
  );

  expect(await screen.findByText('4 quedas hoje')).toBeVisible();
  expect(pppoeAPI.history).toHaveBeenCalledWith(
    'p',
    'a',
    '',
    '',
    '',
    0,
    '',
    'today',
  );
  const table = screen.getByRole('table', { name: 'Histórico' });
  expect(within(table).getByText('cliente-01')).toBeVisible();
  expect(within(table).getByText('Maria Silva')).toBeVisible();
  expect(within(table).getByText('peer-request')).toBeVisible();
  expect(within(table).getByText('CCR-CENTRO')).toBeVisible();
  expect(within(table).getByText('Não informado nesta leitura')).toBeVisible();
  expect(
    screen.getByText(
      /Só quedas: a sessão que ainda está aberta não entra.*As de um concentrador só: ficha dele › PPP › Histórico\./,
    ),
  ).toBeVisible();
  expect(
    screen.getByText('Quedas PPP de todos os concentradores'),
  ).toBeVisible();

  fireEvent.change(screen.getByLabelText('Período'), {
    target: { value: '24h' },
  });
  await waitFor(() =>
    expect(pppoeAPI.history).toHaveBeenCalledWith(
      'p',
      'a',
      '',
      '',
      '',
      0,
      '',
      '24h',
    ),
  );

  fireEvent.change(screen.getByLabelText('Período'), {
    target: { value: '7d' },
  });
  await waitFor(() =>
    expect(pppoeAPI.history).toHaveBeenCalledWith(
      'p',
      'a',
      '',
      '',
      '',
      0,
      '',
      '7d',
    ),
  );

  fireEvent.doubleClick(within(table).getByText('Maria Silva').closest('tr')!);
  expect(open).toHaveBeenCalledWith({
    device: 'ccr1',
    observation: '',
    row: 'r-11',
    login: 'cliente-01',
    originPPP: true,
  });
});

it('shows Nenhuma queda no período when empty', async () => {
  const { sum } = historyResult(0);
  vi.mocked(pppoeAPI.history).mockResolvedValue({
    code: 'OK',
    profile_id: 'p',
    activation_id: 'a',
    data: { total: 0, history: [] },
  });
  vi.mocked(pppCatalogAPI.summary).mockResolvedValue(sum);

  render(
    <PPPHistoryPanel profile="p" activation="a" devices={devices} active />,
  );
  expect(await screen.findByText('Nenhuma queda no período')).toBeVisible();
  expect(screen.getByText('0 quedas hoje')).toBeVisible();
});

it('shows Ainda fora when still_out is true and formatted duration when outage_seconds is present', async () => {
  const { hist, sum } = historyResult(2);
  hist.data!.total = 2;
  hist.data!.history = [
    { ...hist.data!.history![0], id: 21, still_out: true },
    {
      ...hist.data!.history![0],
      id: 22,
      login: 'cliente-02',
      outage_seconds: 185,
      row: { ...hist.data!.history![0].row, login: 'cliente-02' },
    },
  ];
  vi.mocked(pppoeAPI.history).mockResolvedValue(hist);
  vi.mocked(pppCatalogAPI.summary).mockResolvedValue(sum);

  render(
    <PPPHistoryPanel profile="p" activation="a" devices={devices} active />,
  );
  const table = await screen.findByRole('table', { name: 'Histórico' });
  expect(within(table).getByText('Ainda fora')).toBeVisible();
  expect(
    within(table).queryByText('Não informado nesta leitura'),
  ).not.toBeInTheDocument();
  expect(within(table).getByText('3 min 5 s')).toBeVisible();
});

it('resets to page 1 when second page returns CURSOR_INVALID', async () => {
  const { hist, sum } = historyResult(60);
  hist.data!.total = 60;
  hist.data!.next_cursor = 'cur-2';
  vi.mocked(pppoeAPI.history)
    .mockResolvedValueOnce(hist)
    .mockResolvedValueOnce({
      code: 'CURSOR_INVALID',
      profile_id: 'p',
      activation_id: 'a',
    })
    .mockResolvedValueOnce(hist);
  vi.mocked(pppCatalogAPI.summary).mockResolvedValue(sum);

  render(
    <PPPHistoryPanel profile="p" activation="a" devices={devices} active />,
  );
  await screen.findByText('cliente-01');
  fireEvent.click(screen.getByRole('button', { name: 'Próxima' }));
  await waitFor(() => expect(pppoeAPI.history).toHaveBeenCalledTimes(3));
  expect(pppoeAPI.history).toHaveBeenLastCalledWith(
    'p',
    'a',
    '',
    '',
    '',
    0,
    '',
    'today',
  );
});

it('shows distinct title/footer per mode and opens concentrator sheet on link click', async () => {
  const { hist, sum } = historyResult(1);
  vi.mocked(pppoeAPI.history).mockResolvedValue(hist);
  vi.mocked(pppCatalogAPI.summary).mockResolvedValue(sum);
  const openEquipment = vi.fn();

  const { rerender } = render(
    <PPPHistoryPanel
      profile="p"
      activation="a"
      devices={devices}
      openEquipment={openEquipment}
      active
    />,
  );
  expect(
    await screen.findByText('Quedas PPP de todos os concentradores'),
  ).toBeVisible();
  expect(
    screen.getByText(
      /As de um concentrador só: ficha dele › PPP › Histórico\./,
    ),
  ).toBeVisible();
  fireEvent.click(screen.getByRole('button', { name: 'CCR-CENTRO' }));
  expect(openEquipment).toHaveBeenCalledWith('ccr1');

  rerender(
    <PPPHistoryPanel
      profile="p"
      activation="a"
      device="ccr1"
      devices={devices}
      openEquipment={openEquipment}
      active
    />,
  );
  expect(await screen.findByText('Histórico de quedas')).toBeVisible();
  expect(
    screen.getByText(/Todas as quedas da rede: Eventos › Quedas PPP\./),
  ).toBeVisible();
});
