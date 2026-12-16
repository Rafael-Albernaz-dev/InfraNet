import {
  act,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from '@testing-library/react';
import { afterEach, expect, it, vi } from 'vitest';
import { EnlaceObservedStation } from './enlace-observed-station';
import type {
  RadioReading,
  RadioLink,
  EnlaceView,
} from '../equipment/radio-api';
import { SessionEnlace } from './enlace-session';
import { radioAPI, pppCatalogAPI } from '../../platform/wails/presentation';
import { equipmentAPI, type Device } from '../equipment/equipment-api';
import type { RadioLinkPanelProps } from './radio-link-props';
const scope = { profile_id: 'synthetic', activation_id: 'active' };
afterEach(() => vi.restoreAllMocks());
it('preserves the observed AP while a newer session observation is pending', async () => {
  vi.useFakeTimers();
  try {
    vi.setSystemTime(new Date('2026-11-26T12:00:00Z'));
    const enlace = vi
      .spyOn(radioAPI, 'enlace')
      .mockResolvedValueOnce({
        ...scope,
        code: 'OK',
        data: {
          total: 0,
          more: false,
          next_offset: 0,
          enlace: {
            state: 'failed',
            stage: 3,
            interface: '',
            login: 'fixture',
            address: '',
            ap_ids: ['ap-fixture'],
            station_observed_at: '2026-11-26T11:59:43Z',
            reason: 'DEVICE_ADDRESS_INVALID',
            choices: [
              { ap_id: 'ap-fixture', name: 'AP sintético', signal: '' },
            ],
          },
        },
      })
      .mockImplementation(() => new Promise(() => {}));
    const panel: RadioLinkPanelProps = {
      ...{ profile: scope.profile_id, activation: scope.activation_id },
      device: { id: 'router', name: 'Sintético' } as Device,
      observation: 'old',
      row: 'old-row',
      pppoeUptime: '',
      blocked: false,
      compact: true,
      identity: { login: 'fixture', caller_id: '02:00:00:00:00:01' },
    };
    const view = render(<SessionEnlace {...panel} />);
    await act(() => vi.advanceTimersByTimeAsync(0));
    expect(screen.getByText(/há 17 s/)).toBeVisible();
    expect(screen.getByRole('alert')).toHaveTextContent(
      'Confira o endereço no concentrador',
    );
    view.rerender(<SessionEnlace {...panel} observation="new" row="new-row" />);
    await act(() => vi.advanceTimersByTimeAsync(1000));
    expect(enlace).toHaveBeenCalledTimes(2);
    expect(screen.getByText(/Visto no AP sintético pelo MAC/)).toBeVisible();
    expect(screen.getByText(/há 18 s/)).toBeVisible();
    expect(screen.queryByText(/Carregando/)).toBeNull();
  } finally {
    vi.useRealTimers();
  }
});
it('keeps the AP sighting in the summary when CPE access fails without a VLAN map', async () => {
  vi.spyOn(equipmentAPI, 'get').mockResolvedValue({
    ...scope,
    code: 'NOT_FOUND',
  });
  vi.spyOn(radioAPI, 'enlace').mockResolvedValue({
    ...scope,
    code: 'OK',
    data: {
      total: 0,
      more: false,
      next_offset: 0,
      enlace: {
        state: 'failed',
        stage: 3,
        interface: 'vlan1004',
        login: 'client',
        address: '192.0.2.5',
        ap_ids: ['north'],
        choices: [{ ap_id: 'north', name: 'AP-NORTE', signal: '-61 dBm' }],
        reason: 'DEADLINE_EXCEEDED',
      },
    },
  });
  render(
    <SessionEnlace
      profile="synthetic"
      activation="active"
      device={{ id: 'concentrator', name: 'Concentrador' } as Device}
      observation="observation"
      row="row"
      pppoeUptime="1 h"
      blocked={false}
      compact
    />,
  );
  expect(await screen.findByText(/Visto no AP-NORTE pelo MAC/)).toBeVisible();
  expect(screen.getByRole('alert')).toBeVisible();
});

it('waits for the operator to choose the AP with its signal before mounting', async () => {
  vi.spyOn(pppCatalogAPI, 'list').mockResolvedValue({
    ...scope,
    code: 'OK',
    data: { entries: [], total: 0 },
  });
  vi.spyOn(radioAPI, 'enlace').mockResolvedValue({
    ...scope,
    code: 'OK',
    data: {
      total: 0,
      more: false,
      next_offset: 0,
      enlace: {
        state: 'two',
        stage: 2,
        interface: 'vlan1004',
        login: 'client',
        address: '100.64.0.1',
        ap_ids: ['north', 'south'],
        choices: [
          { ap_id: 'north', name: 'AP-NORTE', signal: '-61 dBm' },
          { ap_id: 'south', name: 'AP-SUL', signal: '-79 dBm' },
        ],
      },
    },
  });
  const confirm = vi
    .spyOn(radioAPI, 'confirmEnlace')
    .mockImplementation(async () => {
      vi.mocked(radioAPI.enlace).mockResolvedValue({
        ...scope,
        code: 'OK',
        data: {
          total: 0,
          more: false,
          next_offset: 0,
          enlace: {
            state: 'mounting',
            stage: 3,
            interface: 'vlan1004',
            login: 'client',
            address: '100.64.0.1',
            ap_ids: ['north', 'south'],
          },
        },
      });
      return { ...scope, code: 'OK' };
    });
  render(
    <SessionEnlace
      profile="synthetic"
      activation="active"
      device={{ id: 'concentrator', name: 'Concentrador' } as Device}
      observation="observation"
      row="row"
      pppoeUptime="1 h"
      blocked={false}
    />,
  );
  const button = await screen.findByRole('button', { name: 'Confirmar AP' });
  expect(button).toBeDisabled();
  expect(confirm).not.toHaveBeenCalled();
  expect(screen.getByText(/-61 dBm/)).toBeVisible();
  expect(screen.getByText(/-79 dBm/)).toBeVisible();
  expect(
    screen.queryByRole('button', { name: 'Atualizar índice' }),
  ).not.toBeInTheDocument();
  fireEvent.click(screen.getByRole('radio', { name: /AP-SUL/ }));
  fireEvent.click(button);
  await waitFor(() =>
    expect(confirm).toHaveBeenCalledWith('synthetic', 'active', {
      device_id: 'concentrator',
      observation_id: 'observation',
      row_id: 'row',
      confirm_ap: 'south',
    }),
  );
  await screen.findByText(/Montando o enlace deste cliente/);
  expect(
    screen.queryByRole('button', { name: 'Confirmar AP' }),
  ).not.toBeInTheDocument();
  expect(
    screen.getByRole('button', { name: 'Vínculo manual (casos especiais)' }),
  ).toBeVisible();
});

it('shows how to link the VLAN in the session summary when the daemon returns null APs', async () => {
  vi.spyOn(radioAPI, 'enlace').mockResolvedValue({
    ...scope,
    code: 'OK',
    data: {
      total: 0,
      more: false,
      next_offset: 0,
      enlace: {
        state: 'unlinked',
        stage: 0,
        interface: 'vlan1004',
        login: 'client',
        address: '100.64.0.1',
        ap_ids: null,
      },
    },
  });
  render(
    <SessionEnlace
      profile="synthetic"
      activation="active"
      device={{ id: 'concentrator', name: 'Concentrador' } as Device}
      observation="observation"
      row="row"
      pppoeUptime="1 h"
      blocked={false}
      compact
    />,
  );
  expect(
    await screen.findByRole('button', { name: 'Ligar esta VLAN a um AP' }),
  ).toBeEnabled();
  expect(
    screen.queryByRole('button', { name: 'Vincular a CPE' }),
  ).not.toBeInTheDocument();
});

it('counts Enlace contention across retries and offers recovery after the total deadline', async () => {
  vi.useFakeTimers();
  try {
    vi.spyOn(pppCatalogAPI, 'list').mockResolvedValue({
      ...scope,
      code: 'OK',
      data: { entries: [], total: 0 },
    });
    const enlace = vi
      .spyOn(radioAPI, 'enlace')
      .mockResolvedValueOnce({ ...scope, code: 'BUSY' })
      .mockResolvedValue({ ...scope, code: 'DEADLINE_EXCEEDED' });
    render(
      <SessionEnlace
        profile="synthetic"
        activation="active"
        device={{ id: 'concentrator', name: 'Concentrador' } as Device}
        observation="observation"
        row="row"
        pppoeUptime="1 h"
        blocked={false}
      />,
    );
    const region = within(screen.getByRole('region', { name: 'Enlace rádio' }));
    await act(async () => vi.advanceTimersByTimeAsync(0));
    expect(enlace).toHaveBeenCalledTimes(1);
    expect(region.getAllByRole('status').length).toBeGreaterThan(0);
    expect(region.queryByText('Motivo: BUSY')).toBeNull();
    expect(region.queryByRole('alert')).toBeNull();
    await act(async () => vi.advanceTimersByTimeAsync(4000));
    expect(enlace.mock.calls.length).toBeGreaterThan(1);
    expect(region.getByText('Ainda carregando · 4 s')).toBeVisible();
    await act(async () => vi.advanceTimersByTimeAsync(11000));
    expect(region.getByRole('alert')).toHaveTextContent(
      'Não carregou em 15 s.',
    );
    const calls = enlace.mock.calls.length;
    fireEvent.click(region.getByRole('button', { name: 'Tentar de novo' }));
    await act(async () => vi.advanceTimersByTimeAsync(0));
    expect(enlace.mock.calls.length).toBeGreaterThan(calls);
  } finally {
    vi.useRealTimers();
  }
});

it('shows only the linked CPE channel, CCQ, LAN and rates and stops polling when hidden', async () => {
  vi.useFakeTimers();
  try {
    vi.spyOn(equipmentAPI, 'get').mockResolvedValue({
      ...scope,
      code: 'NOT_FOUND',
    });
    const reading = {
      device_id: 'cpe-fixture',
      compatible: true,
      lan: '100 Mbps full',
      interfaces: [],
      metrics: [
        { name: 'frequency', value: 5200, unit: 'MHz' },
        { name: 'ccq', value: 91, unit: '%' },
        { name: 'rate_tx', value: 72, unit: 'Mbps' },
        { name: 'rate_rx', value: 54, unit: 'Mbps' },
      ],
    } as unknown as RadioReading;
    const current = vi.spyOn(radioAPI, 'current').mockResolvedValue({
      ...scope,
      code: 'OK',
      data: { total: 0, more: false, next_offset: 0, reading },
    });
    const view = {
      link: {
        origin: 'mac',
        ap_id: 'ap-fixture',
        cpe_id: 'cpe-fixture',
      } as RadioLink,
    } as EnlaceView;
    const ui = render(
      <EnlaceObservedStation
        view={view}
        refresh={vi.fn()}
        panel={
          { profile: 'synthetic', activation: 'active' } as RadioLinkPanelProps
        }
      >
        {null}
      </EnlaceObservedStation>,
    );
    await act(() => vi.advanceTimersByTimeAsync(1));
    expect(screen.getByText('100 Mbps full')).toBeVisible();
    expect(screen.getByText(/5.?200 MHz/)).toBeVisible();
    expect(screen.getByText(/91\s*%/)).toBeVisible();
    expect(screen.getByText(/72\/54/)).toBeVisible();
    expect(current).toHaveBeenCalledWith('synthetic', 'active', 'cpe-fixture');
    current.mockResolvedValue({ ...scope, code: 'NOT_FOUND' });
    await act(() => vi.advanceTimersByTimeAsync(2000));
    expect(
      screen.getByTitle('Velocidade e duplex ausentes na leitura da CPE'),
    ).toHaveTextContent('—');
    ui.unmount();
    await act(() => vi.advanceTimersByTimeAsync(4000));
    expect(current).toHaveBeenCalledTimes(2);
  } finally {
    vi.useRealTimers();
  }
});
