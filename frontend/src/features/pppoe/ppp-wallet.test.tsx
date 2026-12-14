import { fireEvent, render, screen, within } from '@testing-library/react';
import { beforeEach, expect, it, vi } from 'vitest';
import { PPPCatalogPanel } from './ppp-catalog-panel';
import { PPP_SESSIONS_FOOTER } from './ppp-columns';
import {
  pppCatalogAPI,
  type PPPEntry,
  type PPResult,
} from '../../platform/wails/presentation';
import { SessionRoute } from '../equipment/session-navigation';

vi.mock('../../platform/wails/presentation', async () =>
  (await import('../../shared/testing/presentation-mock')).presentationMock(),
);
vi.mock('./ppp-page-samples', () => ({
  usePPPPageSamples: (p: { entries: PPPEntry[] }) => ({
    entries: p.entries,
    samplers: null,
  }),
}));

beforeEach(() => {
  vi.clearAllMocks();
});

it('shows blocked count, Bloqueado tag, offline age, and wallet footer on Sessões', async () => {
  const absent = new Date(Date.now() - 3 * 24 * 3600 * 1000).toISOString();
  const entries: PPPEntry[] = [
    {
      id: 'r1',
      kind: 'session',
      device_id: 'd1',
      concentrator: 'CCR-CENTRO',
      name: 'cliente-0006',
      observation_id: 'o1',
      state: 'ONLINE',
      blocked: true,
      online: 1,
      registrations: 0,
      session: {
        row_id: 'r1',
        remote_id: '*1',
        session_id: 's1',
        login: 'cliente-0006',
        address: '10.88.0.6',
        caller_id: '',
        state: 'ONLINE',
        blocked: true,
        uptime: { known: true, min: 3600e9, max: 3600e9 },
        duplicates: 1,
      },
    },
    {
      id: 'r2',
      kind: 'session',
      device_id: 'd1',
      concentrator: 'CCR-CENTRO',
      name: 'cliente-0007',
      observation_id: 'o1',
      state: 'OFFLINE',
      online: 0,
      registrations: 0,
      session: {
        row_id: 'r2',
        remote_id: '*2',
        session_id: 's2',
        login: 'cliente-0007',
        address: '198.51.100.7',
        caller_id: '',
        state: 'OFFLINE',
        absent_end: absent,
        uptime: { known: false, min: 0, max: 0 },
        duplicates: 0,
      },
    },
  ];
  vi.mocked(pppCatalogAPI.list).mockResolvedValue({
    code: 'OK',
    profile_id: 'p',
    activation_id: 'a',
    data: {
      entries,
      total: 2,
      counts: { ONLINE: 62, OFFLINE: 10, BLOCKED: 2 },
      options: { state: ['ONLINE', 'OFFLINE', 'Bloqueado'] },
      sources: [
        {
          device_id: 'd1',
          name: 'CCR-CENTRO',
          read_at: new Date().toISOString(),
          fresh: true,
        },
      ],
    },
  });

  render(
    <PPPCatalogPanel profile="p" activation="a" screen="sessions" active />,
  );
  expect(await screen.findByText(/62 ONLINE/)).toBeVisible();
  expect(screen.getByText(/\(2 bloqueados\)/)).toBeVisible();
  expect(screen.getByText('10 OFFLINE')).toBeVisible();
  const blockedRow = screen.getByText('cliente-0006').closest('tr')!;
  expect(within(blockedRow).getByText('Bloqueado')).toHaveClass('tag');
  const offlineRow = screen.getByText('cliente-0007').closest('tr')!;
  expect(within(offlineRow).getByText(/há 3 d/)).toBeVisible();
  expect(screen.getByTitle(PPP_SESSIONS_FOOTER)).toBeVisible();
});

it('shows wallet counts, Sem sessão vista, Bloqueado, and switches to non-clickable italic Removidos', async () => {
  const open = vi.fn();
  const secretsPage: PPResult = {
    code: 'OK',
    profile_id: 'p',
    activation_id: 'a',
    data: {
      total: 2,
      counts: { TOTAL: 2, BLOCKED: 1, DISABLED: 1, REMOVED: 1 },
      options: {
        state: ['ONLINE', 'OFFLINE', 'Bloqueado', 'Sem sessão vista'],
      },
      entries: [
        {
          id: '*1',
          kind: 'secret',
          device_id: 'd1',
          concentrator: 'CCR-CENTRO',
          name: 'cliente-0090',
          client: 'Cliente 0090',
          profile: 'Bloqueados',
          disabled: true,
          state: '',
          blocked: true,
          online: 0,
          registrations: 0,
        },
      ],
    },
  };
  const removedPage: PPResult = {
    code: 'OK',
    profile_id: 'p',
    activation_id: 'a',
    data: {
      total: 1,
      counts: { TOTAL: 2, BLOCKED: 1, DISABLED: 1, REMOVED: 1 },
      entries: [
        {
          id: '*9',
          kind: 'removed',
          device_id: 'd1',
          concentrator: 'CCR-CENTRO',
          name: 'cliente-0081',
          client: 'Cliente 0081',
          profile: 'Plano 50M',
          state: 'REMOVED',
          at: '2026-11-19T09:00:00Z',
          online: 0,
          registrations: 0,
        },
      ],
    },
  };
  vi.mocked(pppCatalogAPI.list).mockImplementation(async (_p, _a, _d, q) =>
    q.screen === 'removed' ? removedPage : secretsPage,
  );

  render(
    <SessionRoute.Provider
      value={{
        active: false,
        open,
        back: () => {},
        leave: () => {},
      }}
    >
      <PPPCatalogPanel profile="p" activation="a" screen="secrets" active />
    </SessionRoute.Provider>,
  );

  expect(await screen.findByText('2 cadastros · 1 bloqueados')).toBeVisible();
  const secretRow = screen.getByText('cliente-0090').closest('tr')!;
  expect(secretRow).toHaveAttribute('data-inativa');
  expect(within(secretRow).getByText('Sem sessão vista')).toBeVisible();
  expect(within(secretRow).getByText('Bloqueado')).toHaveClass('tag');

  fireEvent.click(screen.getByRole('button', { name: 'Ver removidos (1)' }));
  expect(await screen.findByText('1 removidos no último ano')).toBeVisible();
  const remRow = screen.getByText('cliente-0081').closest('tr')!;
  expect(remRow).toHaveAttribute('data-inativa');
  expect(remRow).not.toHaveClass('click');
  expect(
    within(remRow).getByText(/Removido do roteador · notado em \d{2}\/\d{2}/),
  ).toBeVisible();
  fireEvent.click(remRow);
  expect(open).not.toHaveBeenCalled();

  fireEvent.click(screen.getByRole('button', { name: 'Voltar aos cadastros' }));
  expect(await screen.findByText('2 cadastros · 1 bloqueados')).toBeVisible();
});
