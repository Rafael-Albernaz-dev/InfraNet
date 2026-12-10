import { useState } from 'react';
import {
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from '@testing-library/react';
import { afterEach, expect, it, vi } from 'vitest';
import { equipmentAPI, type Device } from '../equipment/equipment-api';
import { radioAPI, type RadioResult } from '../equipment/radio-api';
import { RadioRoles } from '../equipment/radio-contract';
import { pppCatalogAPI } from '../../platform/wails/presentation';
import { useAPInterfaceBindings } from './ap-interface-bindings';
import { EquipmentRadioChain } from './equipment-radio-chain';
import { RadioAPPPP } from './radio-ap-ppp';
import type { RadioEquipmentState } from './radio-equipment-state';

const scope = { profile_id: 'synthetic', activation_id: 'active', code: 'OK' };
const ap = {
  id: 'ap-current',
  name: 'AP Sul',
  role: RadioRoles.ap,
  active: true,
} as Device;
const previousAP = { ...ap, id: 'ap-other', name: 'AP Norte' };
const concentrator = {
  id: 'concentrator',
  name: 'Concentrador Central',
  role: 'concentrator',
  address: '192.0.2.5',
  active: true,
} as Device;
const binding = {
  concentrator_id: concentrator.id,
  concentrator_name: concentrator.name,
  interface: 'vlan1005',
  service: 'service-test',
};
const entry = {
  id: 'server',
  device_id: concentrator.id,
  concentrator: concentrator.name,
  name: binding.service,
  interface: binding.interface,
  vlan: 1005,
  kind: 'server',
  online: 0,
  registrations: 0,
};

function Harness({ devices }: { devices: Device[] }) {
  const [host, setHost] = useState<HTMLDivElement | null>(null);
  const props = {
    profile: 'synthetic',
    activation: 'active',
    device: ap,
    blocked: false,
    devices,
  };
  const apBindings = useAPInterfaceBindings(props, host?.ownerDocument);
  const state = { ...props, apBindings, radio: {} } as RadioEquipmentState;
  return (
    <div ref={setHost}>
      <EquipmentRadioChain state={state} />
      <RadioAPPPP state={state} />
    </div>
  );
}

function fixture({
  linked = false,
  offline = false,
  suggestion = previousAP,
} = {}) {
  const target = offline
    ? {
        ...concentrator,
        pulse: {
          state: 'OFFLINE',
          checked_at: new Date().toISOString(),
        } as Device['pulse'],
      }
    : concentrator;
  const devices = [ap, previousAP, target];
  const result = (apIds: string[]): RadioResult => ({
    ...scope,
    data: {
      total: 0,
      more: false,
      next_offset: 0,
      interface_aps: apIds.length ? [{ ...binding, ap_ids: apIds }] : [],
      vlan_suggestions: {
        'concentrator|vlan1005': {
          ap_id: suggestion.id,
          name: suggestion.name,
          count: 6,
        },
      },
    },
  });
  let current = linked ? [previousAP.id] : [];
  vi.spyOn(equipmentAPI, 'list').mockResolvedValue({
    ...scope,
    data: { devices, credentials: [], next_cursor: 0, vault_available: true },
  });
  vi.spyOn(pppCatalogAPI, 'list').mockResolvedValue({
    ...scope,
    data: { entries: [{ ...entry, invalid: offline }], total: 1 },
  });
  vi.spyOn(radioAPI, 'interfaceAPs').mockImplementation(async () =>
    result(current),
  );
  const save = vi
    .spyOn(radioAPI, 'setInterfaceAPs')
    .mockImplementation(async (_p, _a, input) => {
      if (input.map_move) current = [...current, input.map_move.ap_id];
      return result(current);
    });
  render(<Harness devices={devices} />);
  return save;
}

async function open() {
  fireEvent.click(
    await screen.findByRole('button', { name: 'Ligar a um concentrador' }),
  );
  return within(await screen.findByRole('dialog'));
}

afterEach(() => vi.restoreAllMocks());

it('shows the other AP and updates the card and chain after linking', async () => {
  const save = fixture({ linked: true, suggestion: ap });
  const dialog = await open();
  expect(await dialog.findByText('AP Norte')).toBeVisible();
  expect(
    dialog.getByText('Sugerida: 6 clientes deste AP foram vistos nesta VLAN.'),
  ).toBeVisible();
  fireEvent.click(dialog.getByRole('button', { name: 'Ligar' }));
  expect(
    await screen.findByRole('button', { name: 'Ligar outra VLAN' }),
  ).toBeVisible();
  expect(
    screen.getByRole('link', { name: 'Concentrador: Concentrador Central' }),
  ).toBeVisible();
  expect(screen.getByText('service-test · vlan1005')).toBeVisible();
  expect(save).toHaveBeenCalledOnce();
});

it('sends only this AP when an unrelated AP is suggested for the selected VLAN', async () => {
  const save = fixture();
  const dialog = await open();
  expect(
    await dialog.findByText('Nenhum AP ligado nesta VLAN ainda.'),
  ).toBeVisible();
  fireEvent.click(dialog.getByRole('button', { name: 'Ligar' }));
  await waitFor(() =>
    expect(save).toHaveBeenCalledExactlyOnceWith('synthetic', 'active', {
      map_move: {
        ap_id: ap.id,
        concentrator_id: concentrator.id,
        from_interface: '',
        to_interface: 'vlan1005',
        revision: 0,
        append: true,
      },
    }),
  );
});

it('shows an offline concentrator with no valid saved server and disables linking', async () => {
  const save = fixture({ offline: true });
  const dialog = await open();
  expect(
    await dialog.findByRole('option', {
      name: /Concentrador Central.*OFFLINE/,
    }),
  ).toBeVisible();
  expect(
    await dialog.findByText(
      'Concentrador OFFLINE, sem interface PPPoE válida na leitura salva.',
    ),
  ).toBeVisible();
  expect(dialog.getByRole('button', { name: 'Ligar' })).toBeDisabled();
  expect(save).not.toHaveBeenCalled();
});

it('presents an AP without PPPoE clients as unmapped and offers optional linking', async () => {
  fixture();
  expect(
    await screen.findByText('Nenhuma interface ligada a este AP.'),
  ).toBeVisible();
  expect(
    screen.getByRole('button', { name: 'Ligar a um concentrador' }),
  ).toBeEnabled();
  expect(screen.queryByRole('alert')).toBeNull();
});
