import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterEach, expect, it, vi } from 'vitest';
import { SessionEnlace } from './enlace-session';
import { radioAPI, pppCatalogAPI } from '../../platform/wails/presentation';
import { equipmentAPI, type Device } from '../equipment/equipment-api';
const scope = { profile_id: 'synthetic', activation_id: 'active' };
afterEach(() => vi.restoreAllMocks());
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
  expect(await screen.findByText('Visto no AP AP-NORTE')).toBeVisible();
  expect(screen.getByText(/-61 dBm/)).toBeVisible();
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
    screen
      .getByText('VLANs do concentrador e vínculo manual (casos especiais)')
      .closest('details'),
  ).not.toHaveAttribute('open');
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
