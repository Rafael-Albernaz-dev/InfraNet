import { fireEvent, render, screen, within } from '@testing-library/react';
import { afterEach, expect, it, vi } from 'vitest';
import { Equipment } from './app/test-equipment-shell';
import { openDeviceSheet } from './app/test-navigation';
import { equipmentAPI, radioAPI } from './platform/wails/presentation';
import { RadioFamilies, RadioRoles } from './features/equipment/radio-contract';
import { data, device } from './shared/testing/equipment-test-fixture';
import { resetEquipmentMocks } from './shared/testing/equipment-setup';
import { reading, response } from './shared/testing/radio-test-fixtures';

vi.mock('./platform/wails/presentation', async () =>
  (await import('./shared/testing/presentation-mock')).presentationMock(),
);

afterEach(() => vi.restoreAllMocks());

it('shows the same age in the CPE sheet header as in the radio cards', async () => {
  resetEquipmentMocks();
  const clock = vi
    .spyOn(Date, 'now')
    .mockReturnValue(Date.parse('2026-11-24T12:00:04Z'));
  const cpe = {
    ...device,
    name: 'Antena de teste',
    role: RadioRoles.cpe,
    fingerprint: 'pinned',
    radio_summary: { observed_at: '2026-11-24T11:35:00Z', version: 'WOM' },
  };
  vi.mocked(equipmentAPI.list).mockResolvedValue(data([cpe]));
  vi.mocked(radioAPI.current).mockResolvedValue({
    ...response({
      reading: {
        ...reading,
        device_id: cpe.id,
        revision: cpe.revision,
        family: RadioFamilies.intelbrasWOM,
        perspective: 'CPE',
        observed_at: '2026-11-24T12:00:00Z',
        clients: [],
      },
    }),
    profile_id: 'X',
    activation_id: 'a',
  });
  render(<Equipment profile="X" activation="a" connected />);
  fireEvent.click(await screen.findByRole('button', { name: 'Mostrar' }));
  fireEvent.click(
    within(screen.getByRole('menu', { name: 'Mostrar' })).getByRole(
      'checkbox',
      { name: /^CPEs/i },
    ),
  );
  await openDeviceSheet(cpe.name);
  fireEvent.click(screen.getByRole('tab', { name: 'Resumo' }));
  expect(await screen.findByText(/atualizado há 4 s/)).toBeVisible();
  expect((await screen.findAllByText(/^SSH · há 4 s$/)).length).toBeGreaterThan(
    0,
  );
  clock.mockReturnValue(Date.parse('2026-11-24T12:00:07Z'));
  fireEvent.click(screen.getByRole('tab', { name: 'Enlace' }));
  expect(await screen.findByText(/atualizado há 7 s/)).toBeVisible();
  expect(await screen.findByText(/^SSH · há 7 s$/)).toBeVisible();
});

it('shows an identified CPE family in the inventory without an origin badge', async () => {
  resetEquipmentMocks();
  localStorage.clear();
  vi.mocked(equipmentAPI.list).mockResolvedValue(
    data([
      {
        ...device,
        name: 'Antena de teste',
        role: RadioRoles.cpe,
        model_label: 'Intelbras WOM (família)',
        cpe_login: {
          login: 'cliente-teste',
          origin: 'enlace',
          created_at: '2026-11-24T12:00:00Z',
        },
      },
    ]),
  );
  render(<Equipment profile="X" activation="a" connected />);
  fireEvent.click(await screen.findByRole('button', { name: 'Mostrar' }));
  fireEvent.click(
    within(screen.getByRole('menu', { name: 'Mostrar' })).getByRole(
      'checkbox',
      { name: /^CPEs/i },
    ),
  );
  fireEvent.click(screen.getByRole('button', { name: 'Colunas' }));
  fireEvent.click(screen.getByRole('checkbox', { name: 'Modelo' }));
  const row = await screen.findByRole('row', { name: /Antena de teste/ });
  expect(row).toHaveTextContent('Intelbras WOM (família)');
  expect(row).not.toHaveTextContent('criada pelo Enlace');
});
