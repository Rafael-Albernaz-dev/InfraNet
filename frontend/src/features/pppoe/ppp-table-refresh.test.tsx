import { useState } from 'react';
import {
  act,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from '@testing-library/react';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { PPPCatalogPanel } from './ppp-catalog-panel';
import { PPPoE } from './pppoe';
import {
  SessionRoute,
  type SessionRouteTarget,
} from '../equipment/session-navigation';
import {
  pppCatalogAPI,
  pppoeAPI,
  type PPPEntry,
  type PPResult,
} from '../../platform/wails/presentation';
import type { Device } from '../equipment/equipment-api';

vi.mock('../../platform/wails/presentation', async () =>
  (await import('../../shared/testing/presentation-mock')).presentationMock(),
);
vi.mock('./ppp-page-samples', () => ({
  usePPPPageSamples: (p: { entries: PPPEntry[] }) => ({
    entries: p.entries,
    samplers: null,
  }),
}));

const sessionEntry: PPPEntry = {
  id: 'e1',
  kind: 'session',
  device_id: 'd1',
  concentrator: 'CCR 1',
  name: 'cliente01',
  observation_id: 'obs-1',
  online: 1,
  registrations: 0,
  session: {
    row_id: 'r1',
    remote_id: '*1',
    session_id: 's1',
    login: 'cliente01',
    address: '198.51.100.1',
    caller_id: '',
    state: 'ONLINE',
    uptime: { known: true, min: 1e9, max: 1e9 },
    duplicates: 1,
  },
};

function catalogPage(entries: PPPEntry[], total: number, next = ''): PPResult {
  return {
    code: 'OK',
    profile_id: 'p',
    activation_id: 'a',
    data: {
      entries,
      total,
      next_cursor: next,
      options: { state: ['ONLINE'], concentrator: ['CCR 1'] },
      catalog_dates: { d1: new Date().toISOString() },
    },
  };
}

beforeEach(() => {
  vi.clearAllMocks();
});

afterEach(() => {
  vi.useRealTimers();
});

it('keeps block ready, pager enabled, and rereads only current cursor on 5s refresh', async () => {
  vi.useFakeTimers({ shouldAdvanceTime: true });
  let resolveRefresh: ((r: PPResult) => void) | undefined;
  let calls = 0;
  vi.mocked(pppCatalogAPI.list).mockImplementation(
    async (_p, _a, _d, _q, c) => {
      calls++;
      if (!c) return catalogPage([sessionEntry], 100, 'cursor-p2');
      if (calls === 2)
        return catalogPage(
          [{ ...sessionEntry, id: 'e2', name: 'cliente02' }],
          100,
          '',
        );
      return new Promise<PPResult>((resolve) => {
        resolveRefresh = resolve;
      });
    },
  );

  const { container } = render(
    <PPPCatalogPanel profile="p" activation="a" screen="sessions" active />,
  );
  await screen.findByText('cliente01');
  fireEvent.click(screen.getByRole('button', { name: 'Próxima' }));
  await screen.findByText('cliente02');
  expect(vi.mocked(pppCatalogAPI.list)).toHaveBeenCalledTimes(2);

  await act(async () => {
    vi.advanceTimersByTime(5000);
  });
  await waitFor(() => expect(pppCatalogAPI.list).toHaveBeenCalledTimes(3));
  expect(vi.mocked(pppCatalogAPI.list).mock.calls[2][4]).toBe('cursor-p2');

  const block = container.querySelector('[data-state]')!;
  expect(block).toHaveAttribute('data-state', 'ready');
  expect(screen.queryByText('atualizando…')).toBeNull();
  expect(screen.getByRole('button', { name: 'Anterior' })).not.toBeDisabled();

  await act(async () => {
    resolveRefresh?.(
      catalogPage([{ ...sessionEntry, id: 'e2', name: 'cliente02' }], 100, ''),
    );
  });
});

it('opens clickable session rows from any cell and omits hover highlight where there is no destination', async () => {
  const open = vi.fn();
  const serverEntry: PPPEntry = {
    id: 'srv1',
    kind: 'server',
    device_id: 'd1',
    concentrator: 'CCR 1',
    name: 'pppoe-srv',
    online: 1,
    registrations: 0,
  };
  vi.mocked(pppCatalogAPI.list).mockImplementation(async (_p, _a, _d, q) =>
    catalogPage(q.screen === 'sessions' ? [sessionEntry] : [serverEntry], 1),
  );

  function Harness({ screenName }: { screenName: 'sessions' | 'servers' }) {
    const [target, setTarget] = useState<SessionRouteTarget>();
    return (
      <SessionRoute.Provider
        value={{
          active: !!target,
          target,
          open: (t) => {
            open(t);
            setTarget(t);
          },
          back: () => setTarget(undefined),
          leave: () => setTarget(undefined),
        }}
      >
        <PPPCatalogPanel
          profile="p"
          activation="a"
          screen={screenName}
          active
        />
      </SessionRoute.Provider>
    );
  }

  const view = render(<Harness screenName="sessions" />);
  const ipCell = await screen.findByText('198.51.100.1');
  const sessionRow = ipCell.closest('tr')!;
  expect(sessionRow).toHaveClass('click');
  fireEvent.doubleClick(ipCell);
  expect(open).toHaveBeenCalledWith(
    expect.objectContaining({ device: 'd1', row: 'r1', login: 'cliente01' }),
  );
  expect(within(sessionRow).getByText(/Abrindo…/)).toBeVisible();

  view.rerender(<Harness screenName="servers" />);
  const srvCell = await screen.findByText('pppoe-srv');
  expect(srvCell.closest('tr')).not.toHaveClass('click');
});

it('shows the saved PPP session list without waiting for references', async () => {
  vi.mocked(pppoeAPI.current).mockResolvedValue({
    code: 'OK',
    profile_id: 'p',
    activation_id: 'a',
    data: {
      current: {
        observation_id: 'obs-1',
        count: 1,
        provenance: { ended_at: '2026-11-17T16:00:00Z' },
        quality: { status: 'complete' },
      },
      total: 1,
    },
  });
  vi.mocked(pppoeAPI.list).mockResolvedValue({
    code: 'OK',
    profile_id: 'p',
    activation_id: 'a',
    data: { rows: [sessionEntry.session!], total: 1 },
  });
  vi.mocked(pppoeAPI.references).mockImplementation(
    () => new Promise(() => {}),
  );

  render(
    <PPPoE
      profile="p"
      activation="a"
      device={
        {
          id: 'd1',
          name: 'CCR 1',
          active: true,
          fingerprint: 'fp',
          revision: 1,
        } as Device
      }
      back={() => {}}
    />,
  );
  expect(await screen.findByText('198.51.100.1')).toBeVisible();
  expect(screen.queryByText('Carregando leitura armazenada…')).toBeNull();
});

it('shows stale concentrator notice with Ao vivo when another is fresh, and hides Ao vivo and counts when none is fresh', async () => {
  vi.mocked(pppCatalogAPI.list).mockResolvedValueOnce({
    code: 'OK',
    profile_id: 'p',
    activation_id: 'a',
    data: {
      entries: [sessionEntry],
      total: 1,
      counts: { ONLINE: 1, OFFLINE: 0 },
      sources: [
        {
          device_id: 'd1',
          name: 'CCR-CENTRO',
          read_at: new Date().toISOString(),
          fresh: true,
        },
        {
          device_id: 'd2',
          name: 'CCR-NORTE',
          read_at: '2026-11-19T14:02:00Z',
          fresh: false,
        },
      ],
    },
  });
  const view = render(
    <PPPCatalogPanel profile="p" activation="a" screen="sessions" active />,
  );
  expect(
    await screen.findByText(
      /Sem leitura de CCR-NORTE desde \d{2}:\d{2}\. As sessões dele não aparecem até a próxima leitura\./,
    ),
  ).toBeVisible();
  expect(screen.getByText('Ao vivo')).toBeVisible();
  expect(screen.getByText('1 ONLINE')).toBeVisible();

  vi.mocked(pppCatalogAPI.list).mockResolvedValueOnce({
    code: 'OK',
    profile_id: 'p',
    activation_id: 'a',
    data: {
      entries: [],
      total: 0,
      sources: [
        {
          device_id: 'd1',
          name: 'CCR-CENTRO',
          read_at: '2026-11-19T14:02:00Z',
          fresh: false,
        },
      ],
    },
  });
  view.rerender(
    <PPPCatalogPanel
      profile="p"
      activation="a"
      screen="sessions"
      refresh={1}
      active
    />,
  );
  expect(
    await screen.findByText(
      /Sem leitura: nenhum concentrador respondeu desde \d{2}:\d{2}\./,
    ),
  ).toBeVisible();
  expect(
    screen.getByText('Sem sessões: aguardando leitura nova de um concentrador'),
  ).toBeVisible();
  expect(screen.getByText(/última leitura \d{2}:\d{2}/)).toBeVisible();
  expect(screen.queryByText('Ao vivo')).toBeNull();
  expect(screen.queryByText(/\d+ ONLINE/)).toBeNull();
});

it('shares a pending page on focus, discards another company, and keeps the last good rows on retry', async () => {
  let finishOld: ((value: PPResult) => void) | undefined;
  const oldPage = new Promise<PPResult>((resolve) => {
    finishOld = resolve;
  });
  const activePage = {
    ...catalogPage([{ ...sessionEntry, name: 'empresa atual' }], 1),
    profile_id: 'q',
    activation_id: 'b',
  };
  vi.mocked(pppCatalogAPI.list)
    .mockReturnValueOnce(oldPage)
    .mockResolvedValueOnce(activePage)
    .mockRejectedValueOnce(new Error('serviço indisponível'))
    .mockResolvedValueOnce({
      ...activePage,
      data: {
        ...activePage.data!,
        entries: [{ ...sessionEntry, name: 'empresa recuperada' }],
      },
    });
  const view = render(
    <PPPCatalogPanel profile="p" activation="a" screen="sessions" />,
  );
  const owner = view.container.ownerDocument.defaultView!;
  await waitFor(() => expect(pppCatalogAPI.list).toHaveBeenCalledTimes(1));
  fireEvent(owner, new Event('focus'));
  expect(pppCatalogAPI.list).toHaveBeenCalledTimes(1);

  view.rerender(
    <PPPCatalogPanel profile="q" activation="b" screen="sessions" />,
  );
  expect(await screen.findByText('empresa atual')).toBeVisible();
  await act(async () => finishOld?.(catalogPage([sessionEntry], 1)));
  expect(screen.queryByText('cliente01')).not.toBeInTheDocument();

  fireEvent(owner, new Event('focus'));
  await waitFor(() => expect(pppCatalogAPI.list).toHaveBeenCalledTimes(3));
  expect(screen.queryByRole('alert')).not.toBeInTheDocument();
  expect(screen.getByText('empresa atual')).toBeVisible();

  fireEvent(owner, new Event('focus'));
  expect(await screen.findByText('empresa recuperada')).toBeVisible();
  expect(pppCatalogAPI.list).toHaveBeenCalledTimes(4);
});

it('waits for the third failed read with saved data and clears it on the first success', async () => {
  const fail = { code: 'UNAVAILABLE', profile_id: 'p', activation_id: 'a' };
  vi.mocked(pppCatalogAPI.list)
    .mockResolvedValueOnce(catalogPage([sessionEntry], 1))
    .mockResolvedValueOnce(fail)
    .mockResolvedValueOnce(fail)
    .mockResolvedValueOnce(fail)
    .mockResolvedValueOnce(catalogPage([sessionEntry], 1));
  const view = render(
    <PPPCatalogPanel profile="p" activation="a" screen="sessions" />,
  );
  expect(await screen.findByText('cliente01')).toBeVisible();
  const owner = view.container.ownerDocument.defaultView!;
  for (const count of [2, 3]) {
    await act(async () => fireEvent(owner, new Event('focus')));
    expect(pppCatalogAPI.list).toHaveBeenCalledTimes(count);
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();
    expect(screen.getByText('cliente01')).toBeVisible();
  }
  await act(async () => fireEvent(owner, new Event('focus')));
  expect(await screen.findByRole('alert')).toHaveTextContent(
    'Falhou a leitura salva',
  );
  expect(screen.getByText('cliente01')).toBeVisible();
  expect(screen.getByText('Motivo: UNAVAILABLE')).toBeInTheDocument();
  await act(async () => fireEvent(owner, new Event('focus')));
  expect(screen.queryByRole('alert')).not.toBeInTheDocument();
});

it('shows the saved-reading failure immediately when there is no previous data', async () => {
  vi.mocked(pppCatalogAPI.list).mockResolvedValueOnce({
    code: 'UNAVAILABLE',
    profile_id: 'p',
    activation_id: 'a',
  });
  render(<PPPCatalogPanel profile="p" activation="a" screen="sessions" />);
  expect(await screen.findByRole('alert')).toHaveTextContent(
    'Falhou a leitura salva',
  );
});
