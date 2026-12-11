import { act, render, renderHook } from '@testing-library/react';
import { expect, it, vi } from 'vitest';
import { equipmentAPI } from './equipment-api';
import { useEquipmentNavigator } from './equipment-navigator';
import type { Device, EquipmentResult } from './equipment-api';
vi.mock('./equipment-api', async () =>
  (await import('../../shared/testing/equipment-api-mock')).equipmentAPIMock({
    equipmentMessage: (code: string) => code,
  }),
);
it('resposta de navegação não atravessa ativação nem substitui uma escolha mais recente', async () => {
  let resolve!: (r: EquipmentResult) => void;
  vi.mocked(equipmentAPI.get).mockImplementation(
    () =>
      new Promise((done) => {
        resolve = done;
      }),
  );
  const refs = {
    scope: { current: 'company|active' },
    surface: { current: 0 },
    mounted: { current: true },
  };
  const open = vi.fn();
  const doc = render(<div />).container.ownerDocument;
  const navigation = renderHook(() =>
    useEquipmentNavigator({
      doc,
      profile: 'company',
      activation: 'active',
      scopeRef: refs.scope,
      surfaceRef: refs.surface,
      mountedRef: refs.mounted,
      open,
      error: vi.fn(),
    }),
  );
  const navigate = (id: string) =>
    act(() => navigation.result.current.openById(id));
  const response = {
    code: 'OK',
    profile_id: 'company',
    activation_id: 'active',
    data: {
      device: { id: 'concentrator' } as Device,
      devices: [],
      credentials: [],
      next_cursor: 0,
      vault_available: true,
    },
  };
  navigate('concentrator');
  refs.scope.current = 'company|new-activation';
  await act(async () => resolve(response));
  expect(open).not.toHaveBeenCalled();
  refs.scope.current = 'company|active';
  navigate('concentrator');
  refs.surface.current++;
  await act(async () => resolve(response));
  expect(open).not.toHaveBeenCalled();
  navigate('concentrator');
  await act(async () => resolve(response));
  expect(open).toHaveBeenCalledOnce();
  navigate('concentrator');
  refs.mounted.current = false;
  await act(async () => resolve(response));
  expect(open).toHaveBeenCalledOnce();
});
