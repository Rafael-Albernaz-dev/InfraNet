import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterEach, expect, it, vi } from 'vitest';
import { RadioRoles } from '../equipment/radio-contract';
import { InterfaceAPDialog } from '../equipment/interface-aps';
import { equipmentAPI, type Device } from '../equipment/equipment-api';
import { radioAPI, pppCatalogAPI } from '../../platform/wails/presentation';

afterEach(() => vi.restoreAllMocks());

it('preselects the suggested AP and saves it only on the Ligar click', async () => {
  const scope = {
    profile_id: 'synthetic',
    activation_id: 'active',
    code: 'OK',
  };
  const ap = {
    id: 'radio-ap',
    name: 'Norte',
    role: RadioRoles.ap,
    active: true,
  } as Device;
  vi.spyOn(equipmentAPI, 'list').mockResolvedValue({
    ...scope,
    data: {
      devices: [ap],
      credentials: [],
      next_cursor: 0,
      vault_available: true,
    },
  });
  vi.spyOn(equipmentAPI, 'credentials').mockResolvedValue({
    ...scope,
    data: {
      devices: [],
      credentials: [],
      next_cursor: 0,
      vault_available: true,
    },
  });
  vi.spyOn(pppCatalogAPI, 'list').mockResolvedValue({
    ...scope,
    data: { entries: [], total: 0 },
  });
  vi.spyOn(radioAPI, 'interfaceAPs').mockResolvedValue({
    ...scope,
    data: {
      total: 0,
      more: false,
      next_offset: 0,
      vlan_suggestions: {
        'concentrator|vlan1004': { ap_id: ap.id, name: ap.name, count: 3 },
      },
    },
  });
  const save = vi.spyOn(radioAPI, 'setInterfaceAPs').mockResolvedValue(scope);
  const saved = vi.fn();
  render(
    <InterfaceAPDialog
      profile="synthetic"
      activation="active"
      concentrator="concentrator"
      name="Concentrador"
      iface="vlan1004"
      close={vi.fn()}
      saved={saved}
    />,
  );
  expect(
    await screen.findByText(
      'Sugerido: 3 clientes desta VLAN vistos no AP Norte',
    ),
  ).toBeVisible();
  expect(screen.getByRole('checkbox', { name: /Norte/ })).toBeChecked();
  expect(save).not.toHaveBeenCalled();
  fireEvent.click(screen.getByRole('button', { name: 'Ligar' }));
  await waitFor(() => expect(saved).toHaveBeenCalledOnce());
  expect(save).toHaveBeenCalledExactlyOnceWith('synthetic', 'active', {
    device_id: 'concentrator',
    interface: 'vlan1004',
    ap_ids: [ap.id],
  });
});
