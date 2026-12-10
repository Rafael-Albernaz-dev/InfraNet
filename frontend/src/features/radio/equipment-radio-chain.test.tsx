import { useState } from 'react';
import { fireEvent, render, screen } from '@testing-library/react';
import { afterEach, expect, it, vi } from 'vitest';
import type { Device } from '../equipment/equipment-api';
import { radioAPI } from '../equipment/radio-api';
import { RadioRoles } from '../equipment/radio-contract';
import { EquipmentRadioChain } from './equipment-radio-chain';
import { RadioAPPPP } from './radio-ap-ppp';
import { useAPInterfaceBindings } from './ap-interface-bindings';
import type { RadioEquipmentState } from './radio-equipment-state';

afterEach(() => vi.restoreAllMocks());

it('opens the concentrator observed in session links while the AP keeps its VLAN unmapped', async () => {
  const ap = {
    id: 'ap-norte',
    name: 'AP Norte',
    role: RadioRoles.ap,
  } as Device;
  const concentrator = {
    id: 'concentrator',
    name: 'Concentrador Norte',
  } as Device;
  const openEquipment = vi.fn();
  vi.spyOn(radioAPI, 'interfaceAPs').mockResolvedValue({
    code: 'OK',
    profile_id: 'synthetic',
    activation_id: 'active',
    data: { total: 0, more: false, next_offset: 0, interface_aps: [] },
  });
  const state = {
    profile: 'synthetic',
    activation: 'active',
    device: ap,
    devices: [ap],
    openEquipment,
    radio: {
      view: {
        ap_concentrators: [
          { id: concentrator.id, name: concentrator.name, linked_sessions: 2 },
        ],
      },
    },
  } as unknown as RadioEquipmentState;
  function Scene() {
    const [host, setHost] = useState<HTMLDivElement | null>(null);
    const apBindings = useAPInterfaceBindings(state, host?.ownerDocument);
    const current = { ...state, apBindings };
    return (
      <div ref={setHost}>
        <EquipmentRadioChain state={current} />
        <RadioAPPPP state={current} />
      </div>
    );
  }
  render(<Scene />);
  fireEvent.click(
    screen.getByRole('link', { name: 'Concentrador: Concentrador Norte' }),
  );
  expect(openEquipment).toHaveBeenCalledExactlyOnceWith(concentrator.id);
  expect(await screen.findByText('2 com vínculo confirmado')).toBeVisible();
  expect(screen.getByText('Nenhuma VLAN mapeada para este AP.')).toBeVisible();
});
