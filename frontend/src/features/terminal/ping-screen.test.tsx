import {
  act,
  fireEvent,
  render,
  screen,
  waitFor,
} from '@testing-library/react';
import { beforeEach, expect, it, vi } from 'vitest';
import { consoleAPI } from '../../platform/wails/console';
import { PingScreen } from './ping-screen';

const { output } = vi.hoisted(() => ({ output: vi.fn() }));
vi.mock('./console-emulator', () => ({
  createEmulator: () => ({
    emulator: { write: output, writeln: vi.fn() },
    dispose: vi.fn(),
  }),
  fromBase64: (text: string) => atob(text),
}));
vi.mock('../../platform/wails/console', () => ({
  consoleAPI: { ping: vi.fn(), next: vi.fn(), send: vi.fn(), close: vi.fn() },
}));

const scope = { profile: 'company', activation: 'active' };
const target = {
  device: 'router',
  revision: 1,
  observation: 'obs',
  row: 'subscriber-row',
};

function renderPing(ap?: string, via?: string) {
  const close = vi.fn();
  const view = render(
    <PingScreen
      scope={scope}
      close={close}
      ping={{
        address: '192.0.2.10',
        via: via ?? (ap ? 'Pelo AP' : 'Pelo concentrador'),
        target: { ...target, ap },
      }}
    />,
  );
  return { view, close };
}

beforeEach(() => {
  vi.resetAllMocks();
  vi.mocked(consoleAPI.close).mockResolvedValue(undefined);
  vi.mocked(consoleAPI.send).mockResolvedValue(true);
});

it.each(['Do coletor', 'Deste computador'])(
  'displays the origin provided for the ping window, %s',
  async (via) => {
    vi.mocked(consoleAPI.ping).mockResolvedValue({ id: 'ping', code: 'OK' });
    vi.mocked(consoleAPI.next).mockResolvedValue({ kind: 'ended', code: 'OK' });
    renderPing(undefined, via);
    expect(await screen.findByText(via)).toBeVisible();
  },
);

it.each([
  ['COLLECTOR_UNAVAILABLE', 'Coletor sem resposta.'],
  [
    'COLLECTOR_RELAY_LIMIT',
    'O coletor recusou a conexão porque atingiu o limite.',
  ],
  ['DEADLINE_EXCEEDED', 'O prazo para executar o ping se esgotou.'],
])('explains a failed ping opening with %s', async (code, message) => {
  vi.mocked(consoleAPI.ping).mockResolvedValue({ code });
  renderPing();
  expect(await screen.findByText(message)).toBeVisible();
});

it('resumes the same ping window when the collector returns', async () => {
  vi.mocked(consoleAPI.ping)
    .mockResolvedValueOnce({ code: 'COLLECTOR_UNAVAILABLE' })
    .mockResolvedValueOnce({ id: 'restored', code: 'OK' });
  vi.mocked(consoleAPI.next)
    .mockResolvedValueOnce({ kind: 'output', data: btoa('ping reply') })
    .mockImplementation(() => new Promise(() => undefined));
  const { view } = renderPing();
  expect(await screen.findByText('Coletor sem resposta.')).toBeVisible();
  await waitFor(() => expect(output).toHaveBeenCalledWith('ping reply'), {
    timeout: 3500,
  });
  expect(screen.queryByText('Coletor sem resposta.')).not.toBeInTheDocument();
  view.unmount();
  expect(consoleAPI.close).toHaveBeenCalledWith('restored');
});

it('shows each streamed line and stops the exact connection', async () => {
  vi.mocked(consoleAPI.ping).mockResolvedValue({ id: 'ping-a', code: 'OK' });
  vi.mocked(consoleAPI.next)
    .mockResolvedValueOnce({
      kind: 'output',
      data: btoa('0 192.0.2.10 56 64 3ms'),
    })
    .mockImplementation(() => new Promise(() => undefined));
  const { view } = renderPing();
  await waitFor(() =>
    expect(output).toHaveBeenCalledWith('0 192.0.2.10 56 64 3ms'),
  );
  fireEvent.click(screen.getByRole('button', { name: 'Parar' }));
  await waitFor(() =>
    expect(consoleAPI.send).toHaveBeenCalledWith('ping-a', { kind: 'stop' }),
  );
  view.unmount();
  expect(consoleAPI.close).toHaveBeenCalledWith('ping-a');
});

it('closes a start that returns after its view closes', async () => {
  let complete: (v: { id: string; code: string }) => void = () => undefined;
  vi.mocked(consoleAPI.ping).mockImplementation(
    () =>
      new Promise((resolve) => {
        complete = resolve;
      }),
  );
  const { view } = renderPing();
  await waitFor(() => expect(consoleAPI.ping).toHaveBeenCalledTimes(1));
  view.unmount();
  await act(async () => complete({ id: 'late-session', code: 'OK' }));
  expect(consoleAPI.close).toHaveBeenCalledWith('late-session');
  expect(consoleAPI.next).not.toHaveBeenCalled();
});

it('renews an active AP ping at its deadline and closes the current connection', async () => {
  vi.mocked(consoleAPI.ping)
    .mockResolvedValueOnce({ id: 'ping-first', code: 'OK' })
    .mockResolvedValueOnce({ id: 'ping-renewed', code: 'OK' });
  vi.mocked(consoleAPI.next)
    .mockResolvedValueOnce({
      kind: 'output',
      data: btoa('0 192.0.2.10 56 64 3ms'),
    })
    .mockResolvedValueOnce({ kind: 'ended', code: 'DEADLINE_EXCEEDED' })
    .mockImplementation(() => new Promise(() => undefined));
  const { view } = renderPing('access-point');
  await waitFor(() =>
    expect(consoleAPI.next).toHaveBeenLastCalledWith('ping-renewed'),
  );
  expect(consoleAPI.ping).toHaveBeenCalledTimes(2);
  expect(consoleAPI.ping).toHaveBeenLastCalledWith('company', 'active', {
    ...target,
    ap: 'access-point',
  });
  view.unmount();
  expect(consoleAPI.close).toHaveBeenCalledWith('ping-renewed');
});

it('offers a restart after completion without cancelling the finished connection', async () => {
  vi.mocked(consoleAPI.ping).mockResolvedValue({
    id: 'complete-ping',
    code: 'OK',
  });
  vi.mocked(consoleAPI.next).mockResolvedValue({ kind: 'ended', code: 'OK' });
  const { view } = renderPing('access-point');
  await screen.findByRole('button', { name: 'Recomeçar' });
  view.unmount();
  expect(consoleAPI.close).not.toHaveBeenCalled();
  expect(consoleAPI.send).not.toHaveBeenCalled();
});
