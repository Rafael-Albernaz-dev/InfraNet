import {
  act,
  fireEvent,
  render,
  screen,
  waitFor,
} from '@testing-library/react';
import { beforeEach, expect, it, vi } from 'vitest';
import { pppoeReadAPI } from '../../platform/wails/presentation';
import type { PPResult } from '../../platform/wails/presentation';
import type { Device } from '../equipment/equipment-api';
import { SessionConnectivityTab } from './pppoe-session-info';
import { PingWindowDialog } from './ping-window-dialog';

vi.mock('../../platform/wails/presentation', async () =>
  (await import('../../shared/testing/presentation-mock')).presentationMock({
    pppoeReadAPI: {
      cancel: vi.fn(async () => ({ code: 'OK' })),
      cancelOperation: vi.fn(async () => ({ code: 'OK' })),
      startAP: vi.fn(),
    },
  }),
);

const props = {
  profile: 'p',
  activation: 'a',
  observation: 'o',
  row: 'r',
  address: '198.51.100.1',
  uptime: { known: true, min: 1, max: 2 },
  disabled: false,
  isOffline: false,
  device: {
    id: 'd',
    name: 'CCR sintético',
    active: true,
    revision: 1,
    fingerprint: 'SHA256:synthetic',
  } as Device,
};
beforeEach(() => vi.clearAllMocks());
it('streams one ping, closes on Fechar and cancels a start that finishes after unmount', async () => {
  vi.mocked(pppoeReadAPI.start).mockResolvedValue({
    code: 'OK',
    data: { job: { id: 'j', state: 'RUNNING' } },
  } as PPResult);
  vi.mocked(pppoeReadAPI.status).mockResolvedValue({
    code: 'OK',
    data: {
      job: { id: 'j', state: 'RUNNING' },
      read: {
        scope: 'ping-window',
        rows: [{ kind: 'ping-window', value: '0 198.51.100.1 56 64 3ms' }],
        ping_summary: 'sent=1 received=1 packet-loss=0%',
      },
    },
  } as PPResult);
  const view = render(<SessionConnectivityTab {...props} />);
  fireEvent.click(screen.getByRole('button', { name: 'Ping' }));
  expect(
    await screen.findByRole('dialog', {
      name: 'Ping pelo CCR sintético para 198.51.100.1',
    }),
  ).toBeVisible();
  await waitFor(() =>
    expect(screen.getByText(/sent=1 received=1/)).toHaveAttribute(
      'aria-live',
      'polite',
    ),
  );
  expect(pppoeReadAPI.start).toHaveBeenCalledTimes(1);
  expect(pppoeReadAPI.start).toHaveBeenCalledWith(
    'p',
    'a',
    'd',
    expect.any(String),
    'ping-window',
    'o',
    ['r'],
    1,
  );
  view.rerender(<SessionConnectivityTab {...props} isOffline />);
  expect(screen.getByRole('dialog')).toBeVisible();
  expect(pppoeReadAPI.start).toHaveBeenCalledTimes(1);
  view.rerender(
    <SessionConnectivityTab
      {...props}
      device={{ ...props.device, revision: 2 }}
    />,
  );
  expect(pppoeReadAPI.start).toHaveBeenCalledTimes(1);
  view.rerender(<SessionConnectivityTab {...props} />);
  vi.mocked(pppoeReadAPI.cancel).mockResolvedValueOnce({
    code: 'SERVICE_UNAVAILABLE',
    profile_id: 'p',
    activation_id: 'a',
  });
  fireEvent.click(screen.getByRole('button', { name: 'Fechar' }));
  expect(await screen.findByRole('alert')).toHaveTextContent(
    'Não foi possível confirmar o cancelamento',
  );
  expect(screen.getByRole('dialog')).toBeVisible();
  expect(pppoeReadAPI.start).toHaveBeenCalledTimes(1);
  fireEvent.click(screen.getByRole('button', { name: 'Fechar' }));
  await waitFor(() =>
    expect(pppoeReadAPI.cancel).toHaveBeenCalledWith('p', 'a', 'j'),
  );
  await waitFor(() =>
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument(),
  );
  let finish!: (result: PPResult) => void;
  vi.mocked(pppoeReadAPI.start).mockImplementationOnce(
    () =>
      new Promise((resolve) => {
        finish = resolve;
      }),
  );
  fireEvent.click(screen.getByRole('button', { name: 'Ping' }));
  await waitFor(() => expect(pppoeReadAPI.start).toHaveBeenCalledTimes(2));
  view.unmount();
  await act(async () =>
    finish({
      code: 'OK',
      data: { job: { id: 'late', state: 'RUNNING' } },
    } as PPResult),
  );
  expect(pppoeReadAPI.cancel).toHaveBeenCalledWith('p', 'a', 'late');
});
it('shows OFFLINE without starting SSH or exposing a ping action', () => {
  render(<SessionConnectivityTab {...props} isOffline />);
  expect(screen.getByText('Sem leitura: sessão OFFLINE')).toBeVisible();
  expect(
    screen.queryByRole('button', { name: 'Ping' }),
  ).not.toBeInTheDocument();
  expect(pppoeReadAPI.start).not.toHaveBeenCalled();
});

function renderAPPing(close: () => void) {
  return render(
    <PingWindowDialog
      profile="p"
      activation="a"
      deviceId="d"
      revision={1}
      observation="o"
      row="r"
      pingAP="lab-ap"
      name="AP sintético"
      address="198.51.100.1"
      close={close}
    />,
  );
}

it('renews an active AP ping at its deadline and cancels the current read on Fechar', async () => {
  const start = vi.mocked(pppoeReadAPI.startAP);
  const close = vi.fn();
  start
    .mockResolvedValueOnce({
      code: 'OK',
      data: { job: { id: 'first', state: 'RUNNING' } },
    } as PPResult)
    .mockResolvedValueOnce({
      code: 'OK',
      data: { job: { id: 'second', state: 'RUNNING' } },
    } as PPResult);
  vi.mocked(pppoeReadAPI.status)
    .mockResolvedValueOnce({
      code: 'OK',
      data: {
        job: { id: 'first', state: 'FAILED', code: 'DEADLINE_EXCEEDED' },
        read: {
          scope: 'ping-window',
          rows: [{ kind: 'ping-window', value: '0 198.51.100.1 56 64 3ms' }],
          ping_summary: 'sent=1 received=1 packet-loss=0%',
        },
      },
    } as PPResult)
    .mockResolvedValue({
      code: 'OK',
      data: { job: { id: 'second', state: 'RUNNING' } },
    } as PPResult);
  const view = renderAPPing(close);
  try {
    await waitFor(() => expect(start).toHaveBeenCalledTimes(2));
    expect(screen.getByText(/sent=1 received=1/)).toBeVisible();
    expect(screen.queryByRole('button', { name: 'Continuar' })).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Fechar' }));
    await waitFor(() => expect(close).toHaveBeenCalledOnce());
    expect(pppoeReadAPI.cancel).toHaveBeenLastCalledWith('p', 'a', 'second');
    expect(start).toHaveBeenCalledTimes(2);
  } finally {
    view.unmount();
  }
});

it('closes a completed AP ping without requesting cancellation', async () => {
  const close = vi.fn();
  vi.mocked(pppoeReadAPI.startAP).mockResolvedValueOnce({
    code: 'OK',
    data: { job: { id: 'done', state: 'RUNNING' } },
  } as PPResult);
  vi.mocked(pppoeReadAPI.status).mockResolvedValueOnce({
    code: 'OK',
    data: {
      job: { id: 'done', state: 'SUCCEEDED', code: 'OK' },
      read: {
        rows: [{ kind: 'ping-window', value: '0 198.51.100.1 56 64 3ms' }],
        ping_summary: 'sent=3 received=3 packet-loss=0%',
      },
    },
  } as PPResult);
  vi.mocked(pppoeReadAPI.cancel).mockResolvedValueOnce({
    code: 'SERVICE_UNAVAILABLE',
  } as PPResult);
  const view = renderAPPing(close);
  try {
    await screen.findByText(/sent=3 received=3/);
    fireEvent.click(screen.getByRole('button', { name: 'Fechar' }));
    await waitFor(() => expect(close).toHaveBeenCalledOnce());
    expect(pppoeReadAPI.cancel).not.toHaveBeenCalled();
  } finally {
    vi.mocked(pppoeReadAPI.cancel).mockReset();
    vi.mocked(pppoeReadAPI.cancel).mockResolvedValue({
      code: 'OK',
    } as PPResult);
    view.unmount();
  }
});
