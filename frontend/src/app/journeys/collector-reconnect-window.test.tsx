import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import App from '../App';
import { access, equipmentAPI } from '../../platform/wails/presentation';
import {
  sessionAccount as account,
  sessionDevice as device,
  sessionEquipment as equip,
} from '../../shared/testing/session-account-fixture';

vi.mock('../../platform/wails/presentation', async () => ({
  ...(
    await import('../../shared/testing/presentation-mock')
  ).presentationMock(),
  workspaceAPI: { setWindowTitle: vi.fn(async () => undefined) },
}));

const restarted = {
  ...account(),
  instance_id: 'restarted-collector',
  activation_id: 'after-restart',
};

function mockInventory(activation: string) {
  const reply = { ...equip, activation_id: activation };
  vi.mocked(equipmentAPI.get).mockResolvedValue(reply);
  vi.mocked(equipmentAPI.list).mockResolvedValue(reply);
}

async function restartCollector() {
  mockInventory(restarted.activation_id);
  vi.mocked(access.status).mockResolvedValue(restarted);
  await waitFor(
    () =>
      expect(
        vi
          .mocked(equipmentAPI.list)
          .mock.calls.some((call) => call[1] === restarted.activation_id),
      ).toBe(true),
    { timeout: 4000 },
  );
}

beforeEach(() => {
  vi.mocked(access.status).mockResolvedValue(account());
  vi.mocked(access.getBrand).mockResolvedValue(account());
  vi.mocked(access.selectCompany).mockResolvedValue(account());
  mockInventory('activation');
});

afterEach(() => {
  location.hash = '';
});

it('keeps an extra window without the main menu when the collector restarts', async () => {
  location.hash = '#win:eventos/quedas';
  vi.mocked(access.status).mockResolvedValue({
    ...account(),
    open_company: true,
  } as never);
  render(<App />);
  await waitFor(() => expect(location.hash).toBe('#eventos/quedas'));
  expect(screen.queryByRole('link', { name: 'Equipamentos' })).toBeNull();
  vi.mocked(access.getBrand).mockClear();
  vi.mocked(access.status).mockResolvedValue(restarted);
  await waitFor(
    () =>
      expect(access.getBrand).toHaveBeenCalledWith(
        'company',
        restarted.activation_id,
      ),
    { timeout: 4000 },
  );
  expect(screen.queryByRole('link', { name: 'Equipamentos' })).toBeNull();
});

it('keeps an extra window after the session is opened again', async () => {
  location.hash = '#win:eventos/quedas';
  render(<App />);
  await waitFor(() => expect(location.hash).toBe('#eventos/quedas'));
  vi.mocked(access.status).mockResolvedValue({
    ...account(),
    authenticated: false,
    profile_id: '',
    activation_id: '',
  });
  await screen.findByLabelText(/Senha/, {}, { timeout: 4000 });
  vi.mocked(access.status).mockResolvedValue(account());
  await waitFor(() => expect(screen.queryByLabelText(/Senha/)).toBeNull(), {
    timeout: 4000,
  });
  await waitFor(() => expect(location.hash).toBe('#eventos/quedas'));
  await screen.findByRole('heading', { name: /Quedas|Eventos/ });
  expect(screen.queryByRole('link', { name: 'Equipamentos' })).toBeNull();
});

it('keeps the open screen mounted when the collector restarts', async () => {
  render(<App />);
  fireEvent.doubleClick(await screen.findByText('Empresa um'));
  fireEvent.click(await screen.findByRole('link', { name: 'Equipamentos' }));
  await screen.findByRole('cell', { name: device.name });
  const menu = screen.getByRole('link', { name: 'Equipamentos' });
  await restartCollector();
  expect(screen.getByRole('link', { name: 'Equipamentos' })).toBe(menu);
});

it('keeps the equipment rows on screen until the restarted collector answers', async () => {
  render(<App />);
  fireEvent.doubleClick(await screen.findByText('Empresa um'));
  fireEvent.click(await screen.findByRole('link', { name: 'Equipamentos' }));
  await screen.findByRole('cell', { name: device.name });
  vi.mocked(equipmentAPI.list).mockImplementation(() => new Promise(() => {}));
  vi.mocked(access.status).mockResolvedValue(restarted);
  await waitFor(
    () =>
      expect(
        vi
          .mocked(equipmentAPI.list)
          .mock.calls.some((call) => call[1] === restarted.activation_id),
      ).toBe(true),
    { timeout: 4000 },
  );
  expect(screen.getByRole('cell', { name: device.name })).toBeVisible();
});
