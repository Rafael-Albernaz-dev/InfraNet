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
  expect(pppoeAPI.history).toHaveBeenCalledWith('p', 'a', '', '', '', 1, '');
  const table = screen.getByRole('table', { name: 'Histórico' });
  expect(within(table).getByText('cliente-01')).toBeVisible();
  expect(within(table).getByText('Maria Silva')).toBeVisible();
  expect(within(table).getByText('peer-request')).toBeVisible();
  expect(within(table).getByText('CCR-CENTRO')).toBeVisible();
  expect(within(table).getByText('Não informado nesta leitura')).toBeVisible();
  expect(
    screen.getByText(
      'Quedas vistas pelo coletor e motivo lido do log do concentrador. Mantidas por 1 ano.',
    ),
  ).toBeVisible();
  expect(screen.getByText('Histórico de quedas')).toBeVisible();

  fireEvent.change(screen.getByLabelText('Período'), {
    target: { value: '7d' },
  });
  await waitFor(() =>
    expect(pppoeAPI.history).toHaveBeenCalledWith('p', 'a', '', '', '', 7, ''),
  );

  fireEvent.click(within(table).getByText('Maria Silva').closest('tr')!);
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
