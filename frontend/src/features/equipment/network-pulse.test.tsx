import { act, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { NetworkPulse } from './network-pulse-context';
import { useContext, useEffect } from 'react';
import { NetworkBadge, NetworkPulseProvider } from './network-pulse';
import { equipmentAPI } from './equipment-api';
import type { EquipmentResult } from './equipment-api';

vi.mock('../../platform/wails/presentation', async () =>
  (await import('../../shared/testing/presentation-mock')).presentationMock({}),
);
function result(pulse: string, profile = 'p'): EquipmentResult {
  return {
    code: 'OK',
    profile_id: profile,
    activation_id: 'a',
    data: {
      devices: [],
      credentials: [],
      next_cursor: 0,
      vault_available: false,
      pulse_network: pulse,
    },
  };
}
let testDoc: Document;
const flush = () =>
  act(async () => {
    await Promise.resolve();
  });
function Badge(p: { connected?: boolean; profile?: string }) {
  return (
    <NetworkPulseProvider
      profile={p.profile || 'p'}
      activation="a"
      connected={p.connected !== false}
      doc={testDoc}
    >
      <NetworkBadge connected={p.connected !== false} />
    </NetworkPulseProvider>
  );
}
beforeEach(() => {
  testDoc = render(<div />).container.ownerDocument;
  vi.useFakeTimers();
  vi.clearAllMocks();
  vi.spyOn(testDoc, 'visibilityState', 'get').mockReturnValue('visible');
  vi.mocked(equipmentAPI.counters).mockResolvedValue(result('ok'));
});
afterEach(() => {
  vi.useRealTimers();
  vi.restoreAllMocks();
});
it('renews the shell badge after five seconds and service loss overrides the last network state', async () => {
  const view = render(<Badge />);
  await flush();
  expect(screen.getByText('Conectado à rede')).toBeVisible();
  vi.mocked(equipmentAPI.counters).mockResolvedValue(result('no_response'));
  await act(async () => {
    await vi.advanceTimersByTimeAsync(4999);
  });
  expect(equipmentAPI.counters).toHaveBeenCalledTimes(1);
  await act(async () => {
    await vi.advanceTimersByTimeAsync(1);
  });
  expect(screen.getByText('Coletor sem rede')).toBeVisible();
  view.rerender(<Badge connected={false} />);
  expect(screen.getByText('Serviço parado')).toBeVisible();
  expect(screen.queryByText('Conectado à rede')).not.toBeInTheDocument();
});
it('keeps the badge neutral without a good sample and ages the last known pulse', async () => {
  vi.mocked(equipmentAPI.counters).mockResolvedValue({
    ...result(''),
    code: 'BUSY',
  });
  render(<Badge />);
  await flush();
  expect(screen.getByText('Sem atualização')).toBeVisible();
  expect(screen.queryByText('Conectado à rede')).not.toBeInTheDocument();
  vi.mocked(equipmentAPI.counters).mockResolvedValue(result('ok'));
  await act(async () => vi.advanceTimersByTimeAsync(20000));
  expect(screen.getByText('Conectado à rede')).toBeVisible();
  vi.mocked(equipmentAPI.counters).mockResolvedValue({
    ...result(''),
    code: 'BUSY',
  });
  await act(async () => vi.advanceTimersByTimeAsync(16000));
  expect(screen.getByText('Sem atualização há 16 s')).toBeVisible();
});

it('does not poll hidden windows or accept a late reading from the previous company', async () => {
  let finish: (r: EquipmentResult) => void = () => {};
  vi.mocked(equipmentAPI.counters).mockImplementationOnce(
    () =>
      new Promise((resolve) => {
        finish = resolve;
      }),
  );
  const view = render(<Badge />);
  vi.mocked(equipmentAPI.counters).mockResolvedValue(
    result('probe_blocked', 'other'),
  );
  view.rerender(<Badge profile="other" />);
  await flush();
  expect(screen.getByText('Ping sem permissão')).toBeVisible();
  await act(async () => {
    finish(result('ok'));
  });
  expect(screen.getByText('Ping sem permissão')).toBeVisible();
  vi.spyOn(testDoc, 'visibilityState', 'get').mockReturnValue('hidden');
  fireEvent(testDoc, new Event('visibilitychange'));
  const calls = vi.mocked(equipmentAPI.counters).mock.calls.length;
  await act(async () => {
    await vi.advanceTimersByTimeAsync(10000);
  });
  expect(equipmentAPI.counters).toHaveBeenCalledTimes(calls);
});
function ListReader() {
  const { register, publish } = useContext(NetworkPulse);
  useEffect(register, [register]);
  return (
    <button onClick={() => publish('no_response')}>Leitura da lista</button>
  );
}
it('reuses the mounted list reader instead of starting a second polling loop', async () => {
  render(
    <NetworkPulseProvider profile="p" activation="a" connected doc={testDoc}>
      <ListReader />
      <NetworkBadge connected />
    </NetworkPulseProvider>,
  );
  await flush();
  fireEvent.click(screen.getByText('Leitura da lista'));
  expect(screen.getByText('Coletor sem rede')).toBeVisible();
  const calls = vi.mocked(equipmentAPI.counters).mock.calls.length;
  await act(async () => {
    await vi.advanceTimersByTimeAsync(15000);
  });
  expect(equipmentAPI.counters).toHaveBeenCalledTimes(calls);
});

it('shows unified Sem acesso à rede badge with verified and observed reasons in small text', async () => {
  const since = '2026-11-19T14:02:00Z';
  vi.mocked(equipmentAPI.counters).mockResolvedValue({
    ...result('no_edge'),
    data: {
      ...result('no_edge').data!,
      pulse_network_since: since,
      pulse_reason: 'vpn_down',
      pulse_reason_interface: 'ppp0',
      pulse_online: 4,
    },
  });
  render(
    <NetworkPulseProvider profile="p" activation="a" connected doc={testDoc}>
      <NetworkBadge connected />
    </NetworkPulseProvider>,
  );
  await flush();
  const badge = screen.getByRole('status');
  expect(badge).toHaveClass('selo-rede', 'sem');
  expect(badge).toHaveTextContent('Sem acesso à rede');
  expect(badge.querySelector('small')).toHaveTextContent(
    'Conexão VPN (ppp0) desligada neste computador.',
  );

  vi.mocked(equipmentAPI.counters).mockResolvedValue({
    ...result('no_edge'),
    data: {
      ...result('no_edge').data!,
      pulse_reason: 'vpn_down',
      pulse_reason_interface: 'eth0',
    },
  });
  await act(async () => {
    await vi.advanceTimersByTimeAsync(5000);
  });
  expect(badge.querySelector('small')).toHaveTextContent(
    'Interface eth0 desligada neste computador.',
  );

  vi.mocked(equipmentAPI.counters).mockResolvedValue({
    ...result('no_edge'),
    data: {
      ...result('no_edge').data!,
      pulse_network_since: since,
      pulse_reason: 'edge_silent',
    },
  });
  await act(async () => {
    await vi.advanceTimersByTimeAsync(5000);
  });
  expect(badge.querySelector('small')?.textContent).toMatch(
    /^Nenhum roteador de borda responde desde \d{2}:\d{2}\.$/,
  );

  vi.mocked(equipmentAPI.counters).mockResolvedValue({
    ...result('no_response'),
    data: {
      ...result('no_response').data!,
      pulse_reason: 'local_offline',
    },
  });
  await act(async () => {
    await vi.advanceTimersByTimeAsync(5000);
  });
  expect(badge).toHaveTextContent('Coletor sem rede');
  expect(badge.querySelector('small')).toHaveTextContent(
    'Este computador está sem conexão de rede.',
  );
});
