import {
  act,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from '@testing-library/react';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { useScreenRead } from '../../shared/hooks/use-screen-read';
import { CollectorProvider } from '../../features/access/collector/collector-provider';
import {
  localCollector,
  useCollector,
} from '../../features/access/collector/collector-context';
import {
  NetworkBadge,
  NetworkPulseProvider,
} from '../../features/equipment/network-pulse';
import { SessionRoute } from '../../features/equipment/session-navigation';
import { collectorAPI } from '../../platform/wails/collector';
import { equipmentAPI, pppoeAPI } from '../../platform/wails/presentation';
import { waitForSessionReady } from '../../shared/testing/session-ready';
import {
  sessionDevice as device,
  sessionEquipment,
  sessionPP,
  sessionRows,
} from '../../shared/testing/session-account-fixture';
import { PPPMenuSession, PPPoE } from '../pages/pppoe-with-link';

vi.mock('../../platform/wails/presentation', async () =>
  (await import('../../shared/testing/presentation-mock')).presentationMock(),
);

const row = { ...sessionRows[0], state: 'ONLINE' };
const route = {
  active: true,
  target: {
    device: device.id,
    observation: 'obs',
    row: row.row_id,
    login: row.login,
  },
  open: () => {},
  back: () => {},
  leave: () => {},
};
const pending = () => new Promise<never>(() => {});

function Session({ activation }: { activation: string }) {
  return (
    <SessionRoute.Provider value={route}>
      <PPPMenuSession
        sessionTab="history"
        profile="company"
        activation={activation}
        openEquipment={() => {}}
      />
    </SessionRoute.Provider>
  );
}

beforeEach(() => {
  vi.resetAllMocks();
  vi.mocked(equipmentAPI.get).mockResolvedValue(sessionEquipment);
  vi.mocked(pppoeAPI.current).mockResolvedValue(
    sessionPP({
      total: 1,
      current: {
        observation_id: 'obs',
        count: 1,
        context_omitted: true,
        provenance: { ended_at: '2026-11-06T17:02:00Z' },
        quality: { status: 'complete' },
      },
    }),
  );
  vi.mocked(pppoeAPI.detail).mockResolvedValue(
    sessionPP({ rows: [row], total: 1 }),
  );
});

afterEach(() => {
  vi.useRealTimers();
  vi.restoreAllMocks();
});

it('keeps the open session on screen until the restarted collector answers', async () => {
  vi.mocked(pppoeAPI.history).mockResolvedValue(
    sessionPP({ history: [], total: 0 }),
  );
  const view = render(<Session activation="activation" />);
  await waitForSessionReady();
  const drops = () => screen.getByText('0 · 0 · 0');
  await screen.findByText('0 · 0 · 0');
  vi.mocked(equipmentAPI.get).mockImplementation(pending);
  vi.mocked(pppoeAPI.current).mockImplementation(pending);
  vi.mocked(pppoeAPI.detail).mockImplementation(pending);
  vi.mocked(pppoeAPI.history).mockImplementation(pending);
  view.rerender(<Session activation="after-restart" />);
  await waitFor(() =>
    expect(pppoeAPI.current).toHaveBeenCalledWith(
      'company',
      'after-restart',
      device.id,
    ),
  );
  const session = screen.getByRole('region', { name: 'Detalhes da sessão' });
  expect(
    within(session).getByRole('heading', { name: row.login }),
  ).toBeVisible();
  expect(screen.queryByText('Carregando sessão…')).toBeNull();
  expect(screen.queryByText('Abrindo…')).toBeNull();
  expect(drops()).toBeVisible();
});

it.each(['request', 'job'])(
  'frees the session list when the restart drops its pending %s',
  async (stage) => {
    vi.mocked(pppoeAPI.list).mockResolvedValue(
      sessionPP({ rows: [row], total: 1 }),
    );
    vi.mocked(pppoeAPI.start).mockImplementation(async () =>
      stage === 'request'
        ? pending()
        : sessionPP({
            total: 0,
            job: { id: 'lost-job', state: 'RUNNING', code: 'OK' },
          } as never),
    );
    vi.mocked(pppoeAPI.status).mockImplementation(pending);
    const list = (activation: string) => (
      <PPPoE
        profile="company"
        activation={activation}
        device={device}
        back={() => {}}
      />
    );
    const view = render(list('activation'));
    const update = await screen.findByRole('button', { name: 'Atualizar' });
    await waitFor(() => expect(update).toBeEnabled());
    fireEvent.click(update);
    await waitFor(() =>
      stage === 'request'
        ? expect(pppoeAPI.start).toHaveBeenCalled()
        : expect(pppoeAPI.status).toHaveBeenCalled(),
    );
    if (stage === 'request') expect(update).toBeDisabled();
    else expect(await screen.findByText('Parar')).toBeVisible();
    view.rerender(list('after-restart'));
    await waitFor(() =>
      expect(screen.getByRole('button', { name: 'Atualizar' })).toBeEnabled(),
    );
  },
);

it('keeps the last network state, with its age, across a restart', async () => {
  vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval', 'performance'] });
  vi.mocked(equipmentAPI.counters).mockResolvedValue({
    ...sessionEquipment,
    data: { ...sessionEquipment.data, pulse_network: 'ok' },
  } as never);
  const doc = render(<div />).container.ownerDocument;
  const badge = (activation: string) => (
    <NetworkPulseProvider
      profile="company"
      activation={activation}
      connected
      doc={doc}
    >
      <NetworkBadge connected />
    </NetworkPulseProvider>
  );
  const view = render(badge('activation'));
  expect(await screen.findByText('Conectado à rede')).toBeVisible();
  vi.mocked(equipmentAPI.counters).mockImplementation(pending);
  view.rerender(badge('after-restart'));
  expect(screen.getByText('Conectado à rede')).toBeVisible();
  await act(async () => void (await vi.advanceTimersByTimeAsync(16_000)));
  expect(screen.getByText(/^Sem atualização há 1\d s$/)).toBeVisible();
});

function LostNotice({
  read,
  doc,
}: {
  doc: Document;
  read: () => Promise<void>;
}) {
  useScreenRead({
    doc,
    scope: 'synthetic',
    cadence: 10000,
    enabled: true,
    read,
  });
  const { status } = useCollector();
  return <p>{status.connected ? 'com resposta' : 'sem resposta'}</p>;
}

it('clears the lost collector notice as soon as it answers', async () => {
  vi.useFakeTimers();
  const read = vi
    .fn<() => Promise<void>>()
    .mockImplementationOnce(() => new Promise(() => {}))
    .mockResolvedValue(undefined);
  const server = { ...localCollector, code: 'OK', selected: true };
  const status = vi
    .spyOn(collectorAPI, 'status')
    .mockResolvedValue({ ...server, connected: false });
  const contact = vi.spyOn(collectorAPI, 'contact').mockResolvedValue(false);
  const doc = render(<div />).container.ownerDocument;
  render(
    <CollectorProvider
      account="admin"
      doc={doc}
      technician
      settings={false}
      onContact={() => {}}
    >
      <LostNotice doc={doc} read={read} />
    </CollectorProvider>,
  );
  await act(async () => void (await vi.advanceTimersByTimeAsync(0)));
  expect(screen.getByText('sem resposta')).toBeVisible();
  status.mockResolvedValue({ ...server, connected: true });
  contact.mockResolvedValue(true);
  await act(async () => void (await vi.advanceTimersByTimeAsync(2100)));
  expect(screen.getByText('com resposta')).toBeVisible();
  expect(read).toHaveBeenCalledTimes(2);
});
