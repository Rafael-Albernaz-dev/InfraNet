import {
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from '@testing-library/react';
import { expect, it, vi } from 'vitest';
import App from '../App';
import {
  access,
  equipmentAPI,
  pppoeAPI,
  radioAPI,
} from '../../platform/wails/presentation';
import {
  sessionAccount as account,
  sessionEnlace,
  sessionDevice as device,
  sessionRows as rows,
  sessionPP as pp,
  sessionEquipment as equip,
} from '../../shared/testing/session-account-fixture';
import { waitForSessionReady } from '../../shared/testing/session-ready';

vi.mock('../../platform/wails/presentation', async () =>
  (await import('../../shared/testing/presentation-mock')).presentationMock(),
);

const observation = pp({
  current: {
    observation_id: 'obs',
    count: 1,
    context_omitted: true,
    provenance: { ended_at: '2026-11-06T00:00:00Z' },
    quality: { status: 'complete' },
  },
  total: 1,
});
const row = pp({ rows: [rows[0]], total: 1 });

function mockReads(activation: string) {
  const fresh = <T extends { activation_id?: string }>(reply: T) => ({
    ...reply,
    activation_id: activation,
  });
  vi.mocked(equipmentAPI.get).mockResolvedValue(fresh(equip));
  vi.mocked(equipmentAPI.list).mockResolvedValue(fresh(equip));
  vi.mocked(pppoeAPI.current).mockResolvedValue(fresh(observation));
  vi.mocked(pppoeAPI.detail).mockResolvedValue(fresh(row));
  vi.mocked(pppoeAPI.list).mockResolvedValue(fresh(row));
  vi.mocked(radioAPI.enlace).mockResolvedValue(fresh(sessionEnlace));
}

async function openList() {
  vi.mocked(access.status).mockResolvedValue(account());
  vi.mocked(access.getBrand).mockResolvedValue(account());
  vi.mocked(access.selectCompany).mockResolvedValue(account());
  mockReads('activation');
  render(<App />);
  fireEvent.doubleClick(await screen.findByText('Empresa um'));
  fireEvent.click(await screen.findByRole('link', { name: 'Equipamentos' }));
  fireEvent.doubleClick(await screen.findByRole('cell', { name: device.name }));
  fireEvent.click(await screen.findByRole('tab', { name: /^PPP$/ }));
  await screen.findByRole('button', { name: /Detalhar primeiro/ });
}

it('maintains the selected Enlace tab when the collector restarts the same company session', async () => {
  await openList();
  fireEvent.click(screen.getByRole('button', { name: /Detalhar primeiro/ }));
  fireEvent.click(
    within(await waitForSessionReady()).getByRole('tab', { name: 'Enlace' }),
  );
  expect(
    await screen.findByRole('region', { name: 'Enlace rádio' }),
  ).toBeVisible();
  const activation = 'after-restart';
  vi.mocked(access.status).mockResolvedValue({
    ...account(),
    instance_id: 'restarted-daemon',
    activation_id: activation,
  });
  mockReads(activation);
  await waitFor(
    () =>
      expect(radioAPI.enlace).toHaveBeenCalledWith(
        'company',
        activation,
        expect.anything(),
      ),
    { timeout: 3000 },
  );
  expect(screen.getByRole('tab', { name: 'Enlace' })).toHaveAttribute(
    'aria-selected',
    'true',
  );
  expect(screen.getByRole('region', { name: 'Enlace rádio' })).toBeVisible();
});
