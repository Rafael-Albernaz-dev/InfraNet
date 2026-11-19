import {
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from '@testing-library/react';
import { expect, it, vi } from 'vitest';
import { EquipmentSummaryStatistics } from './equipment-summary-statistics';
import {
  deviceMonitoringAPI,
  pppCatalogAPI,
} from '../../platform/wails/presentation';
import type { Device } from './equipment-api';
vi.mock('../../platform/wails/presentation', async () =>
  (await import('../../shared/testing/presentation-mock')).presentationMock({}),
);
const device = { id: 'synthetic', revision: 1 } as Device;
it('reabre projeção local após erro e não converte ausência de reinícios em zero', async () => {
  vi.mocked(pppCatalogAPI.summary)
    .mockRejectedValueOnce(new Error('offline'))
    .mockResolvedValue({
      code: 'OK',
      profile_id: 'p',
      activation_id: 'a',
      data: {
        total: 0,
        summary: {
          online: 2,
          offline: 1,
          drops_today: 1,
          plans: 1,
          servers: 1,
          invalid_servers: 0,
          falling_servers: 0,
          unlinked_servers: 1,
        },
      },
    });
  vi.mocked(deviceMonitoringAPI.current).mockResolvedValue({
    code: 'OK',
    profile_id: 'p',
    activation_id: 'a',
    data: { total: 0 },
  });
  const view = render(
    <EquipmentSummaryStatistics profile="p" activation="a" device={device} />,
  );
  const clients = screen.getByText('Clientes').closest('.block') as HTMLElement;
  await within(clients).findByRole('alert');
  expect(screen.queryByText('Nenhum reinício encontrado')).toBeNull();
  fireEvent.click(
    within(clients).getByRole('button', { name: 'Tentar novamente' }),
  );
  await screen.findByText('2');
  expect(screen.queryByRole('alert')).toBeNull();
  expect(
    screen.getAllByText('Não informado nesta leitura').length,
  ).toBeGreaterThan(0);
  view.rerender(
    <EquipmentSummaryStatistics
      profile="other"
      activation="b"
      device={device}
    />,
  );
  await waitFor(() => expect(screen.queryByText('2')).toBeNull());
  expect(await screen.findAllByRole('alert')).toHaveLength(3);
});

it('exibe Cadastros, Offline sem 24 h, Sem sessão vista e Bloqueados entre os cadastros', async () => {
  vi.mocked(pppCatalogAPI.summary).mockResolvedValue({
    code: 'OK',
    profile_id: 'p',
    activation_id: 'a',
    data: {
      total: 0,
      summary: {
        wallet: 58,
        online: 50,
        offline: 6,
        never_seen: 2,
        blocked: 2,
        drops_today: 5,
        plans: 3,
        servers: 4,
        invalid_servers: 1,
        falling_servers: 1,
        unlinked_servers: 2,
      },
    },
  });
  vi.mocked(deviceMonitoringAPI.current).mockResolvedValue({
    code: 'OK',
    profile_id: 'p',
    activation_id: 'a',
    data: { total: 0 },
  });
  render(
    <EquipmentSummaryStatistics profile="p" activation="a" device={device} />,
  );
  const clients = screen.getByText('Clientes').closest('.block') as HTMLElement;
  expect(await within(clients).findByText('58')).toBeVisible();
  expect(within(clients).getByText('Cadastros')).toBeVisible();
  expect(within(clients).getByText('Offline')).toBeVisible();
  expect(within(clients).queryByText('Offline (24 h)')).toBeNull();
  expect(within(clients).getByText('Sem sessão vista')).toBeVisible();
  expect(within(clients).getByText('entre os cadastros')).toBeVisible();
});
