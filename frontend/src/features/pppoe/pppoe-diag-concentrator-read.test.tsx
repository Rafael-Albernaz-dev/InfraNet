import {
  act,
  render,
  screen,
  fireEvent,
  waitFor,
} from '@testing-library/react';
import { beforeEach, expect, it, vi } from 'vitest';
import { pppoeReadAPI } from '../../platform/wails/presentation';
import type { Device } from '../equipment/equipment-api';
import { RadioCodes } from '../equipment/radio-contract';
import { ConcentratorRead } from './pppoe-diag-concentrator-read';
import { PPPoEDiagnostics } from './pppoe-diag-views';

vi.mock('../../platform/wails/presentation', async () =>
  (await import('../../shared/testing/presentation-mock')).presentationMock({}),
);
const api = vi.mocked(pppoeReadAPI);
vi.mock('../../shared/ui/HeaderAction', () => ({
  HeaderAction: ({ children }: { children: React.ReactNode }) => children,
}));

const context = { profile_id: 'profile', activation_id: 'activation' };
const device = {
  id: 'concentrator',
  revision: 4,
  active: true,
  fingerprint: 'pin',
  credential_id: 'credential',
} as Device;
const job = { id: 'job', state: 'RUNNING', code: 'OK' };
const reading = {
  scope: 'conc-dns',
  started_at: '2026-11-25T12:00:00Z',
  ended_at: '2026-11-25T12:00:01Z',
  duration_ns: 1000000000,
  rows: [],
};
const ok = { ...context, code: 'OK' };
function Panel({
  scope,
  current = device,
  secondary,
}: {
  scope: string;
  current?: Device;
  secondary?: string;
}) {
  return (
    <ConcentratorRead
      profile="profile"
      activation="activation"
      title="Leitura"
      scope={scope}
      secondary={secondary}
      device={current}
    >
      {(result) => <p>Dados de {result.scope}</p>}
    </ConcentratorRead>
  );
}

beforeEach(() => {
  vi.resetAllMocks();
  api.start.mockResolvedValue({ ...ok, data: { job, total: 0 } });
  api.cancel.mockResolvedValue(ok);
  api.cancelOperation.mockResolvedValue(ok);
});

it('reads only the mounted subtab, again on Atualizar, and no longer polls after leaving', async () => {
  api.status.mockResolvedValue({
    ...ok,
    data: {
      job: { ...job, state: 'SUCCEEDED' },
      read: reading,
      total: 0,
    },
  });
  const { rerender } = render(<p>Resumo</p>);
  expect(api.start).not.toHaveBeenCalled();
  rerender(<Panel scope="conc-dns" />);
  expect(await screen.findByText('Dados de conc-dns')).toBeVisible();
  expect(api.start.mock.calls.map((args) => args[4])).toEqual(['conc-dns']);
  const firstOperation = api.start.mock.calls[0][3];
  expect(api.cancelOperation).toHaveBeenCalledWith(
    'profile',
    'activation',
    device.id,
    firstOperation,
  );
  fireEvent.click(screen.getByRole('button', { name: 'Atualizar' }));
  await waitFor(() => expect(api.start).toHaveBeenCalledTimes(2));
  const secondOperation = api.start.mock.calls[1][3];
  rerender(<p>Resumo</p>);
  expect(api.cancelOperation).toHaveBeenCalledWith(
    'profile',
    'activation',
    device.id,
    secondOperation,
  );
  expect(api.start.mock.calls.every((args) => args[4] === 'conc-dns')).toBe(
    true,
  );
});

it('explains access refusal or a missing credential without starting a reading', () => {
  const denied = {
    ...device,
    access_failure: { code: RadioCodes.REMOTE_AUTH_FAILED },
  };
  const { rerender } = render(<Panel scope="conc-dns" current={denied} />);
  expect(
    screen.getByText('Sem acesso ao concentrador: senha recusada.'),
  ).toBeVisible();
  rerender(
    <Panel scope="conc-dns" current={{ ...device, credential_id: '' }} />,
  );
  expect(screen.getByText('Selecione uma credencial em Acesso.')).toBeVisible();
  expect(api.start).not.toHaveBeenCalled();
});

it('shows the supplied service cause in RADIUS without starting an SSH read', () => {
  const read = {
    profile: 'profile',
    activation: 'activation',
    device: { ...device, role: 'concentrator' },
    scope: 'radius' as const,
    blocked: true,
    blockReason: 'Sem conexão com o serviço.',
  };
  render(<PPPoEDiagnostics {...read} />);
  expect(screen.getByText(read.blockReason)).toBeVisible();
  expect(api.start).not.toHaveBeenCalled();
});

it('shows a retry after timeout and replaces the failed view with a fresh result', async () => {
  api.status.mockResolvedValueOnce({
    ...ok,
    data: {
      job: { ...job, state: 'FAILED', code: 'DEADLINE_EXCEEDED' },
      total: 0,
    },
  });
  api.status.mockResolvedValue({
    ...ok,
    data: {
      job: { ...job, state: 'SUCCEEDED' },
      read: reading,
      total: 0,
    },
  });
  render(<Panel scope="conc-dns" />);
  fireEvent.click(
    await screen.findByRole('button', { name: 'Tentar novamente' }),
  );
  expect(await screen.findByText('Dados de conc-dns')).toBeVisible();
  expect(api.start).toHaveBeenCalledTimes(2);
});

it('refreshes Saúde two seconds after the last result and stops on exit', async () => {
  vi.useFakeTimers();
  try {
    api.status.mockResolvedValue({
      ...ok,
      data: {
        job: { ...job, state: 'SUCCEEDED' },
        read: { ...reading, scope: 'conc-health' },
        total: 0,
      },
    });
    const { unmount } = render(<Panel scope="conc-health" />);
    await act(() => vi.advanceTimersByTimeAsync(1));
    expect(api.start).toHaveBeenCalledTimes(1);
    await act(() => vi.advanceTimersByTimeAsync(1998));
    expect(api.start).toHaveBeenCalledTimes(1);
    await act(() => vi.advanceTimersByTimeAsync(2));
    expect(api.start).toHaveBeenCalledTimes(2);
    unmount();
    await act(() => vi.advanceTimersByTimeAsync(10000));
    expect(api.start).toHaveBeenCalledTimes(2);
  } finally {
    vi.useRealTimers();
  }
});

it('serializes config and live reads through slow jobs and retains the last successful sample after failure', async () => {
  vi.useFakeTimers();
  try {
    let scope = '';
    let hold = true;
    api.start.mockImplementation(async (...args) => {
      scope = args[4];
      return { ...ok, data: { job, total: 0 } };
    });
    api.status.mockImplementation(async () => ({
      ...ok,
      data: {
        job: { ...job, state: hold ? 'RUNNING' : 'SUCCEEDED' },
        read: { ...reading, scope },
        total: 0,
      },
    }));
    const { unmount } = render(
      <Panel scope="conc-radius-config" secondary="conc-radius-live" />,
    );
    await act(() => vi.advanceTimersByTimeAsync(4000));
    expect(api.start.mock.calls.map((args) => args[4])).toEqual([
      'conc-radius-config',
    ]);
    hold = false;
    await act(() => vi.advanceTimersByTimeAsync(400));
    expect(api.start.mock.calls.map((args) => args[4])).toEqual([
      'conc-radius-config',
      'conc-radius-live',
    ]);
    api.status.mockResolvedValue({
      ...ok,
      data: {
        job: { ...job, state: 'FAILED', code: 'DEADLINE_EXCEEDED' },
        total: 0,
      },
    });
    await act(() => vi.advanceTimersByTimeAsync(2000));
    expect(api.start.mock.calls.map((args) => args[4])).toEqual([
      'conc-radius-config',
      'conc-radius-live',
      'conc-radius-live',
    ]);
    expect(screen.getByRole('alert')).toBeVisible();
    expect(
      screen.getByText('Dados de conc-radius-config').closest('[data-state]'),
    ).toHaveAttribute('data-state', 'failed');
    expect(screen.getByText(/Última leitura bem-sucedida/)).toBeVisible();
    unmount();
  } finally {
    vi.useRealTimers();
  }
});
