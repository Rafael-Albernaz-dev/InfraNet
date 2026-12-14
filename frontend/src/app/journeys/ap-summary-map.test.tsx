import { act, fireEvent, render, screen, within } from '@testing-library/react';
import { beforeEach, expect, it, vi } from 'vitest';
import { RadioEquipment } from '../../features/radio/radio';
import {
  radioAPI as api,
  type RadioReading,
} from '../../features/equipment/radio-api';
import {
  device,
  reading,
  response,
} from '../../shared/testing/radio-test-fixtures';
import {
  columnById,
  inventorySortValue,
} from '../../features/inventory/inventory-columns';
import { RadioRoles } from '../../features/equipment/radio-contract';
import { formatDate } from '../../features/equipment/network-format';
import { equipmentAPI } from '../../features/equipment/equipment-api';

vi.mock('../../features/equipment/radio-api', async () =>
  (await import('../../shared/testing/radio-api-mock')).radioAPIMock({}),
);
vi.mock('../../platform/wails/presentation', async () =>
  (await import('../../shared/testing/presentation-mock')).presentationMock(),
);

const ap = { ...device, role: RadioRoles.ap };
const observedAt = new Date(Date.now() - 120_000).toISOString();
const registrationAt = new Date(Date.now() - 10_000).toISOString();

function metric(name: string, value: number, unit: string) {
  return {
    name,
    value,
    unit,
    quality: 'observed',
    direction: 'receive',
    perspective: 'AP',
    device_id: ap.id,
    interface: 'wlan1',
    observed_at: observedAt,
  };
}

const observed: RadioReading = {
  ...reading,
  perspective: 'AP',
  observed_at: observedAt,
  registration_at: registrationAt,
  interfaces: [
    {
      name: 'wlan1',
      ssid: 'Lab',
      bssid: '02:00:00:00:00:01',
      metrics: [metric('frequency', 5500, 'MHz'), metric('noise', -95, 'dBm')],
    },
  ],
  clients: [
    {
      ...reading.clients[0],
      metrics: [
        metric('signal', -70, 'dBm'),
        metric('ccq_tx', 90, '%'),
        metric('snr', 25, 'dB'),
      ],
    },
  ],
};

function openSummary() {
  render(
    <RadioEquipment
      profile="company"
      activation="active"
      device={ap}
      tab="Resumo"
      blocked={false}
    />,
  );
}

beforeEach(() => {
  vi.resetAllMocks();
  vi.mocked(api.interfaceAPs).mockResolvedValue(
    response({ interface_aps: [] }),
  );
});

it('shows the collected SSID and AP metrics in the radio detail', async () => {
  vi.mocked(api.current).mockResolvedValue(response({ reading: observed }));
  render(
    <RadioEquipment
      profile="company"
      activation="active"
      device={ap}
      tab="Rádio"
      blocked={false}
    />,
  );
  expect(await screen.findByText('Lab')).toBeVisible();
  fireEvent.click(screen.getByRole('tab', { name: 'Desempenho' }));
  for (const [label, value] of [
    ['Ruído', '-95 dBm'],
    ['Sinal', '-70 dBm'],
    ['CCQ', '90 %'],
    ['SNR', '25 dB'],
  ]) {
    const field = screen.getByText(label, { selector: 'dl.kv dt' });
    expect(field.nextElementSibling).toHaveTextContent(value);
    expect(field.nextElementSibling).toBeVisible();
  }
});

it('keeps the power report inside the per-rate detail', async () => {
  const power = '6Mbps:21(22/25),9Mbps:23(24/25)';
  vi.mocked(api.current).mockResolvedValue(
    response({
      reading: {
        ...observed,
        interfaces: [
          {
            ...observed.interfaces[0],
            power,
            power_metrics: [
              metric('power_6Mbps', 21, 'dBm'),
              metric('power_9Mbps', 23, 'dBm'),
            ],
          },
        ],
      },
    }),
  );
  render(
    <RadioEquipment
      profile="company"
      activation="active"
      device={ap}
      tab="Rádio"
      blocked={false}
    />,
  );
  const field = await screen.findByText('Potência TX', {
    selector: 'dl.kv dt',
  });
  expect(field.nextElementSibling).toHaveTextContent('21–23 dBm');
  expect(
    screen.getByText('Leitura original').closest('details'),
  ).not.toHaveAttribute('open');
  expect(
    screen.getByText('6Mbps:21(22/25), 9Mbps:23(24/25)').closest('details'),
  ).not.toHaveAttribute('open');
});

it.each([
  ['AP com clientes', 'AP', observed.clients, 1],
  ['AP vazio', 'AP', [], 0],
  ['estação com upstream', 'CPE', observed.clients, undefined],
] as const)(
  'keeps the inventory and radio summary in agreement for %s',
  async (_name, perspective, clients, expected) => {
    vi.mocked(api.current).mockResolvedValue(
      response({
        reading: { ...observed, perspective, clients: [...clients] },
      }),
    );
    openSummary();
    const label = await screen.findByText('Clientes', { selector: 'dt' });
    expect(label.nextElementSibling).toHaveTextContent(
      expected === undefined ? '—' : String(expected),
    );

    const catalog = {
      ...ap,
      radio_summary: { observed_at: observedAt, clients: expected },
    };
    const live = {
      at: registrationAt,
      clients: 99,
      uptime_seconds: 100,
      cpu: 5,
      fault: '',
    };
    for (const state of [catalog, { ...catalog, live }]) {
      const context = { device: state, now: Date.now(), credentials: [] };
      expect(columnById('online')?.cell(context)).toBe(expected ?? '—');
      expect(inventorySortValue('online', context)).toBe(expected ?? '');
    }
  },
);

it('uses Registration and wireless interface sources for the AP summary', async () => {
  vi.mocked(api.current).mockResolvedValue(
    response({
      reading: {
        ...observed,
        clients: [{ ...observed.clients[0], cpe_id: 'cpe-id' }],
      },
      ap_concentrators: [
        { id: 'ccr-id', name: 'CCR sintético', linked_sessions: 1 },
      ],
    }),
  );
  openSummary();
  expect(await screen.findByText('Lab', { selector: 'dd' })).toBeVisible();
  expect(screen.getByRole('link', { name: 'CCR sintético' })).toHaveAttribute(
    'href',
    expect.stringContaining('ccr-id'),
  );
  expect(
    screen
      .getByText('CPEs', { selector: 'dt' })
      .nextElementSibling?.querySelector('a'),
  ).toHaveAttribute('href', expect.stringContaining('cpe-id'));
  for (const [label, value] of [
    ['Frequência', 'MHz'],
    ['Sinal médio', '-70 dBm'],
    ['CCQ médio', '90 %'],
    ['Ruído', '-95 dBm'],
  ]) {
    expect(
      screen.getByText(label, { selector: 'dt' }).nextElementSibling,
    ).toHaveTextContent(value);
  }
  expect(
    screen.getByText('Clientes', { selector: 'dt' }).nextElementSibling,
  ).toHaveTextContent('1 com CPE vinculada');
  expect(
    screen.getByText('Leitura', { selector: 'dt' }).nextElementSibling,
  ).toHaveTextContent(/há/);
  expect(
    screen.getByText('Rádio', { selector: 'b' }).parentElement,
  ).toHaveTextContent(/há/);
});

it('confirms the saved map revision and reloads the interface shown in the AP sheet', async () => {
  vi.mocked(api.current).mockResolvedValue(
    response({
      reading: observed,
      ap_map_divergence: {
        ap_id: ap.id,
        concentrator_id: 'ccr',
        from_interface: 'vlan-antiga',
        to_interface: 'vlan-nova',
        matching: 8,
        total: 10,
        revision: 3,
      },
    }),
  );
  const bindings = (name: string) =>
    response({
      interface_aps: [
        {
          ap_ids: [ap.id],
          concentrator_id: 'ccr',
          service: 'PPP-Lab',
          interface: name,
        },
      ],
    });
  vi.mocked(api.interfaceAPs)
    .mockResolvedValueOnce(bindings('vlan-antiga'))
    .mockResolvedValue(bindings('vlan-nova'));
  vi.mocked(api.setInterfaceAPs).mockResolvedValue(response());
  openSummary();
  expect(await screen.findByText('PPP-Lab · vlan-antiga')).toBeVisible();
  fireEvent.click(screen.getByRole('button', { name: 'Corrigir o mapa' }));
  fireEvent.click(
    within(screen.getByRole('dialog')).getByRole('button', {
      name: 'Confirmar',
    }),
  );
  expect(
    await screen.findByText(
      'Mapa salvo: vlan-nova → este AP (revisão 4). O Enlace vincula na próxima ronda.',
    ),
  ).toBeVisible();
  expect(await screen.findByText('PPP-Lab · vlan-nova')).toBeVisible();
  expect(screen.queryByText('PPP-Lab · vlan-antiga')).toBeNull();
});

it('uses the upstream link readings for a radio registered as AP but operating as a station', async () => {
  vi.mocked(api.current).mockResolvedValue(
    response({
      reading: {
        ...observed,
        perspective: 'CPE',
        metrics: [metric('signal', -64, 'dBm'), metric('ccq_tx', 97, '%')],
      },
    }),
  );
  openSummary();
  expect(
    (await screen.findByText('Sinal', { selector: 'dt' })).nextElementSibling,
  ).toHaveTextContent('-64 dBm');
  expect(
    screen.getByText('CCQ', { selector: 'dt' }).nextElementSibling,
  ).toHaveTextContent('97 %');
  expect(
    screen.getByText('Clientes', { selector: 'dt' }).nextElementSibling,
  ).toHaveTextContent('—');
});

it('shows when the stored radio and ping were read and retries only Registration in Clientes', async () => {
  const reachable = {
    ...ap,
    pulse: {
      state: 'ONLINE',
      latency_ms: 43.1,
      last_reply: registrationAt,
      checked_at: registrationAt,
      since: observedAt,
    },
  };
  vi.mocked(equipmentAPI.get).mockResolvedValue({
    code: 'OK',
    profile_id: 'company',
    activation_id: 'active',
    data: {
      device: reachable,
      devices: [],
      credentials: [],
      next_cursor: 0,
      vault_available: true,
    },
  });
  vi.mocked(api.current).mockResolvedValue(response({ reading: observed }));
  vi.mocked(api.start).mockResolvedValue(
    response({ job: { id: 'read-radio', state: 'RUNNING', code: 'OK' } }),
  );
  vi.mocked(api.status).mockResolvedValue(
    response({
      job: { id: 'read-radio', state: 'FAILED', code: 'PARTIAL' },
      failure: { reason: 'registration-count', bytes: 100 },
    }),
  );
  const panel = (tab: string) => (
    <RadioEquipment
      profile="company"
      activation="active"
      device={reachable}
      tab={tab}
      blocked={false}
    />
  );
  const view = render(panel('Resumo'));
  fireEvent.click(await screen.findByRole('button', { name: 'Atualizar' }));
  expect(
    await screen.findByText(/A leitura do rádio ficou incompleta/),
  ).toHaveTextContent(
    `Mostrando a leitura salva em ${formatDate(observedAt)}.`,
  );
  expect(
    screen.getByText(/A leitura do rádio ficou incompleta/),
  ).toHaveTextContent(
    `Última resposta ao ping em ${formatDate(registrationAt)}.`,
  );
  view.rerender(panel('Clientes'));
  expect(
    await screen.findByText(/A leitura do rádio ficou incompleta/),
  ).toHaveTextContent(
    `Mostrando a leitura salva em ${formatDate(registrationAt)}.`,
  );
  expect(screen.getByText(/PARTIAL · registration-count/)).toBeInTheDocument();
  fireEvent.click(screen.getByRole('button', { name: 'Tentar novamente' }));
  expect(api.start).toHaveBeenLastCalledWith(
    'company',
    'active',
    expect.objectContaining({ mode: 'registration' }),
  );
});

it('resumes live clients after an occupied round and preserves the table', async () => {
  vi.useFakeTimers();
  vi.mocked(api.current).mockResolvedValue(response({ reading: observed }));
  vi.mocked(api.start)
    .mockResolvedValueOnce({ ...response(), code: 'BUSY' })
    .mockResolvedValue(
      response({ job: { id: 'registration', state: 'RUNNING', code: 'OK' } }),
    );
  let complete!: (value: ReturnType<typeof response>) => void;
  vi.mocked(api.status).mockImplementation(
    () =>
      new Promise((resolve) => {
        complete = resolve;
      }),
  );
  vi.mocked(equipmentAPI.get).mockResolvedValue({
    code: 'OK',
    profile_id: 'company',
    activation_id: 'active',
    data: {
      device: ap,
      devices: [],
      credentials: [],
      next_cursor: 0,
      vault_available: true,
    },
  });
  const view = render(
    <RadioEquipment
      profile="company"
      activation="active"
      device={ap}
      tab="Clientes"
      blocked={false}
      refreshAvailable
    />,
  );
  try {
    await act(async () => vi.advanceTimersByTimeAsync(0));
    const table = screen.getByRole('table');
    const search = screen.getByPlaceholderText('Buscar em todas as colunas');
    fireEvent.change(search, { target: { value: 'CPE-I1' } });
    await act(async () => vi.advanceTimersByTimeAsync(1999));
    expect(api.start).not.toHaveBeenCalled();
    await act(async () => vi.advanceTimersByTimeAsync(1));
    expect(api.start).toHaveBeenCalledWith(
      'company',
      'active',
      expect.objectContaining({ mode: 'registration' }),
    );
    expect(screen.queryByText(/Duas operações já estão em curso/)).toBeNull();
    expect(
      screen.queryByRole('button', { name: 'Tentar novamente' }),
    ).toBeNull();
    await act(async () => vi.advanceTimersByTimeAsync(2000));
    expect(api.start).toHaveBeenCalledTimes(2);
    expect(screen.getByRole('table')).toBe(table);
    expect(search).toHaveValue('CPE-I1');
    expect(screen.queryByRole('button', { name: 'Parar' })).toBeNull();
    expect(screen.queryByText('atualizando…')).toBeNull();
    await act(async () => vi.advanceTimersByTimeAsync(4000));
    expect(api.start).toHaveBeenCalledTimes(2);
    const update = screen.getByRole('button', { name: 'Atualizar' });
    expect(update).toBeEnabled();
    fireEvent.click(update);
    expect(screen.getByRole('button', { name: 'Parar' })).toBeEnabled();
    expect(api.start).toHaveBeenCalledTimes(2);
    await act(async () =>
      complete(
        response({
          job: { id: 'registration', state: 'SUCCEEDED', code: 'OK' },
          reading: {
            ...observed,
            clients: [
              {
                ...observed.clients[0],
                metrics: [metric('signal', -66, 'dBm')],
              },
            ],
          },
        }),
      ),
    );
    expect(screen.getByRole('table')).toBe(table);
    expect(search).toHaveValue('CPE-I1');
    expect(within(table).getByText('— / -66 dBm')).toBeVisible();
  } finally {
    view.unmount();
    vi.useRealTimers();
  }
});
