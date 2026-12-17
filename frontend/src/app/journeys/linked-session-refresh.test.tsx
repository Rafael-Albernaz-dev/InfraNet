import { useState } from 'react';
import {
  act,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from '@testing-library/react';
import { beforeEach, expect, it, vi } from 'vitest';
import { PPPMenu, PPPoE } from '../pages/pppoe-with-link';
import { SessionRoute } from '../../features/equipment/session-navigation';
import {
  equipmentAPI,
  pppCatalogAPI,
  pppoeAPI,
  radioAPI,
  pppoeReadAPI,
} from '../../platform/wails/presentation';
import { waitForSessionReady } from '../../shared/testing/session-ready';
import {
  sessionDevice as device,
  sessionEnlace,
  sessionEquipment,
  sessionRows,
  sessionPP,
} from '../../shared/testing/session-account-fixture';

vi.mock('../../platform/wails/presentation', async () =>
  (await import('../../shared/testing/presentation-mock')).presentationMock(),
);

const row = { ...sessionRows[0], state: 'ONLINE' };
const observation = (id: string) =>
  sessionPP({
    total: 1,
    current: {
      observation_id: id,
      count: 1,
      context_omitted: true,
      provenance: { ended_at: '2026-11-06T17:02:00Z' },
      quality: { status: 'complete' },
    },
  });

beforeEach(() => {
  vi.resetAllMocks();
  vi.mocked(equipmentAPI.get).mockResolvedValue(sessionEquipment);
  vi.mocked(pppoeAPI.current).mockResolvedValue(observation('obs'));
  vi.mocked(pppoeAPI.references).mockResolvedValue(
    sessionPP({ references: [], total: 0 }),
  );
  vi.mocked(pppoeAPI.detail).mockResolvedValue(
    sessionPP({ rows: [row], total: 1 }),
  );
  vi.mocked(pppoeAPI.list).mockResolvedValue(
    sessionPP({ rows: [row], total: 1 }),
  );
  vi.mocked(radioAPI.enlace).mockResolvedValue(sessionEnlace);
  vi.mocked(pppoeReadAPI.cancel).mockResolvedValue(sessionPP());
  vi.mocked(pppoeReadAPI.cancelOperation).mockResolvedValue(sessionPP());
});

function OpenSession({
  menu = false,
  listed = true,
}: {
  menu?: boolean;
  listed?: boolean;
}) {
  const target = {
    device: device.id,
    observation: 'obs',
    row: row.row_id,
    login: row.login,
  };
  return (
    <SessionRoute.Provider
      value={{
        active: true,
        target,
        open: () => {},
        back: () => {},
        leave: () => {},
      }}
    >
      {menu ? (
        <PPPMenu
          profile="company"
          activation="activation"
          devices={listed ? [device] : []}
          available={false}
          openEquipment={() => {}}
        />
      ) : (
        <PPPoE
          profile="company"
          activation="activation"
          device={device}
          back={() => {}}
        />
      )}
    </SessionRoute.Provider>
  );
}

it('uses the same Enlace panel for a session opened by the PPP menu', async () => {
  render(<OpenSession menu />);
  const session = await waitForSessionReady();
  fireEvent.click(within(session).getByRole('tab', { name: 'Enlace' }));
  expect(
    await screen.findByRole('region', { name: 'Enlace rádio' }),
  ).toBeVisible();
});

it('loads the active session without requesting the hidden list or its counts', async () => {
  render(<OpenSession menu />);
  await waitForSessionReady();
  expect(pppoeAPI.current).toHaveBeenCalled();
  expect(pppoeAPI.detail).toHaveBeenCalled();
  expect(pppoeAPI.list).not.toHaveBeenCalled();
  expect(pppCatalogAPI.summary).not.toHaveBeenCalled();
});

it('opens the PPP session while equipment details and blocked counts are pending', async () => {
  vi.mocked(equipmentAPI.get).mockImplementation(
    () => new Promise(() => undefined),
  );
  vi.mocked(pppCatalogAPI.summary).mockImplementation(
    () => new Promise(() => undefined),
  );

  render(<OpenSession menu />);

  expect(await waitForSessionReady()).toBeVisible();
  expect(equipmentAPI.get).toHaveBeenCalledWith(
    'company',
    'activation',
    device.id,
  );
  expect(pppoeAPI.current).toHaveBeenCalledWith(
    'company',
    'activation',
    device.id,
  );
  expect(pppoeAPI.detail).toHaveBeenCalledWith(
    'company',
    'activation',
    device.id,
    'obs',
    row.row_id,
  );
});

it('starts the PPP observation read before the equipment lookup finishes', async () => {
  let resolve!: (value: typeof sessionEquipment) => void;
  vi.mocked(equipmentAPI.get).mockImplementation(
    () =>
      new Promise((done) => {
        resolve = done;
      }),
  );
  render(<OpenSession menu listed={false} />);
  await waitFor(() => expect(pppoeAPI.current).toHaveBeenCalledOnce());
  await act(async () => resolve(sessionEquipment));
  expect(await waitForSessionReady()).toBeVisible();
  expect(pppoeAPI.current).toHaveBeenCalledOnce();
});

it.each([false, true])(
  'retries an unscoped BUSY when opening a session (observation renewed: %s)',
  async (renewed) => {
    const busy = { code: 'BUSY', profile_id: '', activation_id: '' };
    const ready = sessionPP({ rows: [row], total: 1 });
    let attempts = 0;
    const reply = () => (++attempts === 1 ? busy : ready);
    if (renewed) {
      vi.mocked(pppoeAPI.current).mockResolvedValue(observation('new-obs'));
      vi.mocked(pppoeAPI.list).mockImplementation(
        async (_p, _a, _d, _obs, query) =>
          query?.search === row.login ? reply() : ready,
      );
    } else {
      vi.mocked(pppoeAPI.detail).mockImplementation(async () => reply());
    }
    render(<OpenSession menu />);
    await waitFor(
      () => {
        const session = screen.getByRole('region', {
          name: 'Detalhes da sessão',
          busy: false,
        });
        expect(
          within(session).getByRole('heading', { name: row.login }),
        ).toBeVisible();
      },
      { timeout: 4000 },
    );
    expect(attempts).toBe(2);
  },
);

it.each(['OBSERVATION_UNAVAILABLE', 'CURSOR_INVALID'])(
  'recovers a linked session when its observation is replaced (%s)',
  async (expiredCode) => {
    vi.mocked(pppoeAPI.current).mockResolvedValue(observation('obs-atual'));
    vi.mocked(pppoeAPI.list)
      .mockResolvedValueOnce({
        code: expiredCode,
        profile_id: 'company',
        activation_id: 'activation',
      })
      .mockResolvedValue(sessionPP({ rows: [row], total: 1 }));
    render(<OpenSession menu />);
    const session = await screen.findByRole(
      'region',
      { name: 'Detalhes da sessão', busy: false },
      { timeout: 4000 },
    );
    expect(
      within(session).getByRole('heading', { name: row.login }),
    ).toBeVisible();
    expect(pppoeAPI.list).toHaveBeenCalledTimes(2);
  },
);

it('keeps the session on the selected tab when its login reconnects', async () => {
  vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] });
  try {
    render(<OpenSession />);
    const session = await waitForSessionReady();
    fireEvent.click(within(session).getByRole('tab', { name: 'Histórico' }));
    const connected = {
      ...row,
      row_id: 'new-row',
      session_id: 'changed-session',
      address: '192.0.2.52',
    };
    vi.mocked(pppoeAPI.current).mockResolvedValue(
      observation('new-observation'),
    );
    vi.mocked(pppoeAPI.list).mockResolvedValue(
      sessionPP({ rows: [connected], total: 1 }),
    );
    await act(async () => void (await vi.advanceTimersByTimeAsync(5000)));
    expect(
      await screen.findByText(
        /primeiro reconectou às .*192\.0\.2\.20 → 192\.0\.2\.52/,
      ),
    ).toBeVisible();
    expect(screen.getByRole('tab', { name: 'Histórico' })).toHaveAttribute(
      'aria-selected',
      'true',
    );
    expect(screen.getByRole('heading', { name: 'primeiro' })).toBeVisible();
  } finally {
    vi.useRealTimers();
  }
});

function ChangingTarget() {
  const [observation, setObservation] = useState('obs');
  return (
    <SessionRoute.Provider
      value={{
        active: true,
        target: {
          device: device.id,
          observation,
          row: 'row-0',
          login: 'primeiro',
        },
        open: () => {},
        back: () => {},
        leave: () => {},
      }}
    >
      <button onClick={() => setObservation('different-observation')}>
        Trocar alvo
      </button>
      <PPPoE
        profile="company"
        activation="activation"
        device={device}
        back={() => {}}
      />
    </SessionRoute.Provider>
  );
}

it('does not show a prior session when the target observation changes', async () => {
  vi.mocked(pppoeReadAPI.start).mockResolvedValue(
    sessionPP({
      job: { id: 'live-target', state: 'RUNNING', code: 'OK' },
      total: 0,
    }),
  );
  vi.mocked(pppoeReadAPI.status).mockResolvedValue(
    sessionPP({
      job: { id: 'live-target', state: 'RUNNING', code: 'OK' },
      total: 0,
    }),
  );
  render(<ChangingTarget />);
  expect(
    await screen.findByRole('heading', { name: 'primeiro' }),
  ).toBeVisible();
  await waitFor(() => expect(pppoeReadAPI.status).toHaveBeenCalled());
  fireEvent.click(screen.getByRole('button', { name: 'Trocar alvo' }));
  await waitFor(() =>
    expect(
      screen.queryByRole('heading', { name: 'primeiro' }),
    ).not.toBeInTheDocument(),
  );
  expect(
    await screen.findByText(
      'A observação solicitada ainda não está disponível.',
    ),
  ).toBeVisible();
  await waitFor(() =>
    expect(pppoeReadAPI.cancel).toHaveBeenCalledWith(
      'company',
      'activation',
      'live-target',
    ),
  );
});

it('opens on Resumo tab and keeps last session data without skeleton while updating block age on re-read', async () => {
  vi.useFakeTimers({
    toFake: ['setInterval', 'clearInterval', 'Date'],
  });
  try {
    vi.setSystemTime(new Date('2026-11-06T17:10:00Z'));
    vi.mocked(pppoeAPI.current).mockResolvedValue(observation('obs'));
    render(<OpenSession />);
    const session = await waitForSessionReady();
    expect(
      within(session).getByRole('tab', { name: 'Resumo' }),
    ).toHaveAttribute('aria-selected', 'true');
    expect(within(session).getAllByText(/há 8 min/)[0]).toBeVisible();

    vi.mocked(pppoeAPI.current).mockResolvedValue(
      sessionPP({
        total: 1,
        current: {
          observation_id: 'obs-2',
          count: 1,
          context_omitted: true,
          provenance: { ended_at: '2026-11-06T17:10:00Z' },
          quality: { status: 'complete' },
        },
      }),
    );
    vi.mocked(pppoeAPI.list).mockResolvedValue(
      sessionPP({ rows: [row], total: 1 }),
    );
    await act(async () => void (await vi.advanceTimersByTimeAsync(5000)));
    expect(screen.queryByText('Carregando sessão…')).not.toBeInTheDocument();
    expect(screen.getByRole('heading', { name: 'primeiro' })).toBeVisible();
    await waitFor(() =>
      expect(within(session).getAllByText(/· há 5 s/)[0]).toBeVisible(),
    );
  } finally {
    vi.useRealTimers();
  }
});

it('rejects a detail response whose login does not match the route target', async () => {
  vi.mocked(pppoeAPI.detail).mockResolvedValueOnce(
    sessionPP({ rows: [{ ...row, login: 'outro-usuario' }], total: 1 }),
  );
  render(<ChangingTarget />);
  expect(
    await screen.findByText(
      'A sessão retornada não corresponde ao alvo solicitado.',
    ),
  ).toBeVisible();
  expect(
    screen.queryByRole('heading', { name: 'outro-usuario' }),
  ).not.toBeInTheDocument();
});
