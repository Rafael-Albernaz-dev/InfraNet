import { act, fireEvent, render, screen, within } from '@testing-library/react';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { Equipment } from '../../app/pages/equipment';
import { equipmentAPI } from '../equipment/equipment-api';
import type { Device, EquipmentResult } from '../equipment/equipment-api';
import { NetworkBadge, NetworkPulseProvider } from '../equipment/network-pulse';
import { RadioCodes, RadioRoles } from '../equipment/radio-contract';

vi.mock('../../platform/wails/presentation', async (importOriginal) =>
  (await import('../../shared/testing/presentation-mock')).presentationMock(
    {
      access: { status: vi.fn(async () => ({ code: 'OK', columns: [] })) },
    },
    Object.fromEntries(
      Object.entries(
        await importOriginal<Record<string, Record<string, unknown>>>(),
      ).filter(([name]) => !['access', 'equipmentAPI'].includes(name)),
    ),
  ),
);
const device = {
  id: 'd',
  name: 'Synthetic pulse',
  address: '192.0.2.1',
  active: true,
  revision: 1,
} as Device;
function result(state = 'ONLINE', next = 0, network = 'ok'): EquipmentResult {
  const at = new Date().toISOString();
  return {
    code: 'OK',
    profile_id: 'p',
    activation_id: 'a',
    data: {
      devices: [
        {
          ...device,
          pulse: { state, since: at, checked_at: at, last_reply: at },
        },
      ],
      credentials: [],
      next_cursor: next,
      vault_available: false,
      pulse_network: network,
    },
  };
}
async function flush() {
  await act(async () => {
    await Promise.resolve();
  });
}
function open() {
  const view = render(<div />);
  vi.spyOn(
    view.container.ownerDocument,
    'visibilityState',
    'get',
  ).mockReturnValue('visible');
  view.rerender(<Equipment profile="p" activation="a" connected />);
}
beforeEach(() => {
  vi.useFakeTimers();
  vi.setSystemTime(new Date('2026-11-06T12:00:00Z'));
  vi.clearAllMocks();
  vi.mocked(equipmentAPI.list).mockResolvedValue(result());
  vi.mocked(equipmentAPI.credentials).mockResolvedValue(result());
});
afterEach(() => {
  vi.useRealTimers();
  vi.restoreAllMocks();
});
it('renews every five seconds preserving filters, cursor, selection, row and scroll without flashing', async () => {
  const all = result('ONLINE');
  const target = all.data!.devices[0];
  all.data!.devices = Array.from({ length: 50 }, (_, i) => ({
    ...target,
    id: `other-${i}`,
    name: `Other ${i}`,
  })).concat(target);
  vi.mocked(equipmentAPI.list).mockResolvedValue(all);
  open();
  await flush();
  fireEvent.change(screen.getByLabelText('Estado'), {
    target: { value: 'ONLINE' },
  });
  await flush();
  fireEvent.click(screen.getByRole('button', { name: 'Próxima' }));
  await flush();
  fireEvent.click(
    screen.getByRole('checkbox', { name: 'Selecionar Synthetic pulse' }),
  );
  const row = screen.getByText(device.name).closest('tr');
  const scroll = screen.getByRole('table').parentElement!;
  scroll.scrollLeft = 120;
  const before = vi.mocked(equipmentAPI.list).mock.calls.length;
  await act(async () => {
    await vi.advanceTimersByTimeAsync(4999);
  });
  expect(equipmentAPI.list).toHaveBeenCalledTimes(before);
  await act(async () => {
    await vi.advanceTimersByTimeAsync(1);
  });
  expect(equipmentAPI.list).toHaveBeenCalledTimes(before + 1);
  expect(equipmentAPI.list).toHaveBeenLastCalledWith(
    'p',
    'a',
    '',
    0,
    false,
    expect.objectContaining({ all: true }),
  );
  expect(screen.getByLabelText('Estado')).toHaveValue('ONLINE');
  expect(screen.getByText('Página 2 de 2')).toBeVisible();
  expect(
    screen.getByRole('checkbox', { name: 'Selecionar Synthetic pulse' }),
  ).toBeChecked();
  expect(screen.getByText(device.name).closest('tr')).toBe(row);
  expect(scroll.scrollLeft).toBe(120);
  expect(
    screen.queryByText('Carregando equipamentos…'),
  ).not.toBeInTheDocument();
});
it('applies the active local filter to a late full snapshot and the next renewal', async () => {
  open();
  await flush();
  let resolveOld: (r: EquipmentResult) => void = () => {
    throw new Error('not pending');
  };
  vi.mocked(equipmentAPI.list).mockImplementationOnce(
    () =>
      new Promise((resolve) => {
        resolveOld = resolve;
      }),
  );
  await act(async () => {
    await vi.advanceTimersByTimeAsync(5000);
  });
  vi.mocked(equipmentAPI.list).mockResolvedValue(result('OFFLINE'));
  fireEvent.change(screen.getByLabelText('Estado'), {
    target: { value: 'OFFLINE' },
  });
  await flush();
  await act(async () => {
    resolveOld(result('ONLINE'));
  });
  expect(screen.queryByText(device.name)).not.toBeInTheDocument();
  expect(screen.getByLabelText('Estado')).toHaveValue('OFFLINE');
  await act(async () => {
    await vi.advanceTimersByTimeAsync(5000);
  });
  const row = screen.getByText(device.name).closest('tr')!;
  expect(within(row).getByText('OFFLINE')).toHaveClass('st-off');
  expect(within(row).queryByText('ONLINE')).not.toBeInTheDocument();
});
it('pauses while hidden, ignores the pending response and resumes automatically', async () => {
  open();
  await flush();
  const doc = screen.getByLabelText('Estado').ownerDocument;
  let visibility: DocumentVisibilityState = 'visible';
  vi.spyOn(doc, 'visibilityState', 'get').mockImplementation(() => visibility);
  let resolveOld: (r: EquipmentResult) => void = () => {
    throw new Error('not pending');
  };
  vi.mocked(equipmentAPI.list).mockImplementationOnce(
    () =>
      new Promise((resolve) => {
        resolveOld = resolve;
      }),
  );
  await act(async () => {
    await vi.advanceTimersByTimeAsync(5000);
  });
  visibility = 'hidden';
  fireEvent(doc, new Event('visibilitychange'));
  const calls = vi.mocked(equipmentAPI.list).mock.calls.length;
  await act(async () => {
    resolveOld(result('OFFLINE'));
    await vi.advanceTimersByTimeAsync(15000);
  });
  expect(equipmentAPI.list).toHaveBeenCalledTimes(calls);
  expect(
    within(screen.getByText(device.name).closest('tr')!).getByText('ONLINE'),
  ).toBeVisible();
  visibility = 'visible';
  fireEvent(doc, new Event('visibilitychange'));
  await flush();
  expect(equipmentAPI.list).toHaveBeenCalledTimes(calls + 1);
});
it.each([
  [
    'no_response',
    'Nenhum equipamento monitorado respondeu. Quem parou de responder fica Sem estado, sem queda registrada.',
  ],
  [
    'probe_blocked',
    'Este computador não tem permissão para enviar ping. Estado indisponível.',
  ],
])(
  'shows the contractual notice for %s and an unknown state',
  async (network, message) => {
    vi.mocked(equipmentAPI.list).mockResolvedValue(result('', 0, network));
    open();
    await flush();
    expect(screen.getByText(message)).toBeVisible();
    const row = screen.getByText(device.name).closest('tr')!;
    expect(within(row).queryByText('ONLINE')).not.toBeInTheDocument();
    expect(within(row).queryByText('OFFLINE')).not.toBeInTheDocument();
    expect(within(row).getByTitle('Ping há 0 s')).toHaveTextContent('—');
  },
);
it('distinguishes an empty state filter from an empty inventory and recovers through clear filters', async () => {
  vi.mocked(equipmentAPI.list).mockResolvedValue(result());
  open();
  await flush();
  fireEvent.change(screen.getByLabelText('Estado'), {
    target: { value: 'OFFLINE' },
  });
  await flush();
  expect(screen.getByText('Nenhum equipamento encontrado')).toBeVisible();
  expect(
    screen.queryByText('Nenhum equipamento cadastrado'),
  ).not.toBeInTheDocument();
  fireEvent.click(screen.getByRole('button', { name: 'Limpar filtros' }));
  await flush();
  expect(screen.getByLabelText('Estado')).toHaveValue('');
  expect(screen.getByText(device.name)).toBeVisible();
});
it('never lets a list response erase direct navigation to an inactive device outside the filtered list', async () => {
  const empty = result('');
  empty.data!.devices = [];
  const detail = result('');
  detail.data!.device = { ...device, active: false, role: 'other' };
  vi.mocked(equipmentAPI.list).mockResolvedValue(empty);
  vi.mocked(equipmentAPI.get).mockResolvedValue(detail);
  const view = render(<div />);
  vi.spyOn(
    view.container.ownerDocument,
    'visibilityState',
    'get',
  ).mockReturnValue('visible');
  view.rerender(
    <Equipment profile="p" activation="a" connected targetID={device.id} />,
  );
  await flush();
  expect(screen.getByRole('heading', { name: device.name })).toBeVisible();
  await act(async () => {
    await vi.advanceTimersByTimeAsync(5000);
  });
  expect(screen.getByRole('heading', { name: device.name })).toBeVisible();
});

it('uses the current clock for ping age on the five-second renewal', async () => {
  const response = result();
  const checkedAt = new Date(Date.now() - 4000).toISOString();
  response.data!.devices![0].pulse!.checked_at = checkedAt;
  vi.mocked(equipmentAPI.list).mockResolvedValue(response);
  open();
  await flush();
  expect(screen.getByTitle('Ping há 4 s')).toHaveTextContent('ONLINE');
  await act(async () => {
    await vi.advanceTimersByTimeAsync(5000);
  });
  expect(screen.getByTitle('Ping há 9 s')).toHaveTextContent('ONLINE');
});

it('updates live metrics and credential faults on the existing poll without a click', async () => {
  const saved = result();
  const d = saved.data!.devices![0];
  d.result = {
    cpu_percent: 1,
    uptime: '1h',
    version: '6.49.19',
    observed_at: new Date().toISOString(),
  } as NonNullable<Device['result']>;
  d.pppoe = { online: 3, offline: 8 } as NonNullable<Device['pppoe']>;
  vi.mocked(equipmentAPI.list).mockResolvedValue(saved);
  open();
  await flush();
  fireEvent.click(screen.getByRole('button', { name: 'Colunas' }));
  const columns = within(screen.getByRole('menu', { name: 'Colunas' }));
  for (const name of ['Última leitura', 'CPU', 'Clientes offline']) {
    fireEvent.click(columns.getByRole('checkbox', { name }));
  }
  const row = screen.getByText(device.name).closest('tr')!;
  expect(within(row).getByText('1 %')).toBeInTheDocument();
  const live = {
    ...d,
    live: {
      cpu: 99,
      clients: 42,
      uptime_seconds: 7200,
      at: new Date().toISOString(),
      fault: '',
    },
  };
  vi.mocked(equipmentAPI.list).mockResolvedValue({
    ...saved,
    data: { ...saved.data!, devices: [live] },
  });
  await act(async () => {
    await vi.advanceTimersByTimeAsync(5000);
  });
  expect(within(row).getByText('99 %')).toBeInTheDocument();
  expect(within(row).getByRole('cell', { name: '42' })).toBeInTheDocument();
  expect(within(row).getByRole('cell', { name: '8' })).toBeInTheDocument();
  vi.mocked(equipmentAPI.list).mockResolvedValue({
    ...saved,
    data: {
      ...saved.data!,
      devices: [{ ...live, live: { fault: 'refused' } }],
    },
  });
  await act(async () => {
    await vi.advanceTimersByTimeAsync(5000);
  });
  expect(within(row).getByText('SENHA INCORRETA')).toHaveClass('st-off');
  expect(screen.getByText(device.name).closest('tr')).toBe(row);
});

it('shows session-derived CPE presence and last online through renewals and state filters', async () => {
  const response = result('');
  const cpe = {
    ...device,
    role: RadioRoles.cpe,
    cpe_login: {
      login: 'client',
      origin: 'enlace',
      created_at: '2026-11-06T09:00:00Z',
    },
    pulse: undefined,
  } as Device;
  response.data!.devices = [cpe];
  vi.mocked(equipmentAPI.list).mockResolvedValue(response);
  open();
  await flush();
  fireEvent.click(screen.getByRole('button', { name: 'Mostrar' }));
  fireEvent.click(
    within(screen.getByRole('menu', { name: 'Mostrar' })).getByRole(
      'checkbox',
      { name: /^CPEs/i },
    ),
  );
  fireEvent.click(screen.getByRole('button', { name: 'Mostrar' }));
  expect(cpe.pulse).toBeUndefined();
  const row = () => screen.getByText(device.name).closest('tr')!;
  expect(within(row()).getByText('Nunca respondeu')).toBeVisible();
  const checked = '2026-11-06T11:50:00Z';
  const pulse = {
    state: 'ONLINE',
    since: '2026-11-06T10:00:00Z',
    checked_at: checked,
    last_reply: checked,
  };
  const projected = (value: typeof pulse) => ({
    ...response,
    data: { ...response.data!, devices: [{ ...cpe, pulse: value }] },
  });
  vi.mocked(equipmentAPI.list).mockResolvedValue(projected(pulse));
  await act(async () => {
    await vi.advanceTimersByTimeAsync(5000);
  });
  expect(within(row()).getByText('ONLINE')).toHaveClass('st-on');
  expect(within(row()).getByText('ONLINE')).toHaveAttribute(
    'title',
    expect.stringMatching(/^Sessão lida há/),
  );
  const lastSeen = within(row()).getByRole('cell', {
    name: /06\/11/,
  }).textContent!;
  fireEvent.change(screen.getByLabelText('Estado'), {
    target: { value: 'ONLINE' },
  });
  expect(screen.getByText(device.name)).toBeVisible();
  vi.mocked(equipmentAPI.list).mockResolvedValue(
    projected({ ...pulse, state: 'OFFLINE' }),
  );
  await act(async () => {
    await vi.advanceTimersByTimeAsync(5000);
  });
  expect(screen.queryByText(device.name)).not.toBeInTheDocument();
  fireEvent.change(screen.getByLabelText('Estado'), {
    target: { value: 'OFFLINE' },
  });
  expect(within(row()).getByText('OFFLINE')).toHaveClass('st-off');
  expect(within(row()).getByText(lastSeen)).toBeVisible();
  vi.mocked(equipmentAPI.list).mockResolvedValue(
    projected({ ...pulse, state: '', checked_at: '' }),
  );
  await act(async () => {
    await vi.advanceTimersByTimeAsync(5000);
  });
  expect(screen.queryByText(device.name)).not.toBeInTheDocument();
  fireEvent.change(screen.getByLabelText('Estado'), {
    target: { value: 'unknown' },
  });
  expect(screen.getByText(device.name)).toBeVisible();
});

it('shows the no_edge notice with reason, online count and vpn_down interface without a yellow badge', async () => {
  const at = new Date().toISOString();
  const onlineDev = {
    ...device,
    id: 'd-on',
    name: 'CCR-CENTRO',
    pulse: { state: 'ONLINE', since: at, checked_at: at, last_reply: at },
  } as Device;
  vi.mocked(equipmentAPI.list).mockResolvedValue({
    code: 'OK',
    profile_id: 'p',
    activation_id: 'a',
    data: {
      devices: [onlineDev],
      credentials: [],
      next_cursor: 0,
      vault_available: false,
      pulse_network: 'no_edge',
      pulse_network_since: '2026-11-06T11:55:00Z',
      pulse_reason: 'edge_silent',
      pulse_online: 10,
    },
  });
  const view = render(<div />);
  const doc = view.container.ownerDocument;
  vi.spyOn(doc, 'visibilityState', 'get').mockReturnValue('visible');
  view.rerender(
    <NetworkPulseProvider profile="p" activation="a" connected doc={doc}>
      <NetworkBadge connected />
      <Equipment profile="p" activation="a" connected />
    </NetworkPulseProvider>,
  );
  await flush();
  expect(
    screen.getByText(
      new RegExp(
        'Nenhum roteador de borda responde desde \\d{2}:\\d{2}\\. ' +
          '10 equipamentos ainda respondem\\. ' +
          'Quem parou de responder fica Sem estado, sem queda registrada\\.',
      ),
    ),
  ).toBeVisible();

  vi.mocked(equipmentAPI.list).mockResolvedValue({
    code: 'OK',
    profile_id: 'p',
    activation_id: 'a',
    data: {
      devices: [onlineDev],
      credentials: [],
      next_cursor: 0,
      vault_available: false,
      pulse_network: 'no_edge',
      pulse_reason: 'vpn_down',
      pulse_reason_interface: 'ppp0',
      pulse_online: 3,
    },
  });
  await act(async () => {
    await vi.advanceTimersByTimeAsync(5000);
  });
  expect(
    screen.getByText(
      'Conexão VPN (ppp0) desligada neste computador. ' +
        '3 equipamentos ainda respondem. ' +
        'Quem parou de responder fica Sem estado, sem queda registrada.',
    ),
  ).toBeVisible();
  expect(
    screen.queryByText(/Parte da rede sem resposta/),
  ).not.toBeInTheDocument();
});

it('filters responding equipment with failed access and clears the notice on recovery', async () => {
  const response = result();
  const retry = response.data!.devices[0] as Device;
  const healthy = { ...retry, id: 'healthy', name: 'Healthy device' };
  const refusal = {
    ...retry,
    access_failure: { code: RadioCodes.REMOTE_AUTH_FAILED },
  };
  vi.mocked(equipmentAPI.list).mockResolvedValue({
    ...response,
    data: { ...response.data!, devices: [refusal, healthy] },
  });
  open();
  await flush();

  const row = screen.getByText(device.name).closest('tr')!;
  expect(within(row).getByText('Sem acesso')).toHaveClass('st-aviso');
  expect(within(row).getByText('· senha recusada')).toBeVisible();
  fireEvent.click(screen.getByRole('button', { name: 'Ver' }));
  expect(screen.getByText(device.name)).toBeVisible();
  expect(screen.queryByText(healthy.name)).not.toBeInTheDocument();

  vi.mocked(equipmentAPI.list).mockResolvedValue({
    ...response,
    data: { ...response.data!, devices: [retry, healthy] },
  });
  await act(async () => {
    await vi.advanceTimersByTimeAsync(5000);
  });
  expect(screen.queryByRole('button', { name: 'Ver' })).not.toBeInTheDocument();
  expect(screen.queryByText(device.name)).not.toBeInTheDocument();
});
