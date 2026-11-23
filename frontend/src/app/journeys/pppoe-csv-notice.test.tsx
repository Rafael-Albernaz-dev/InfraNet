import {
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from '@testing-library/react';
import { beforeEach, expect, it, vi } from 'vitest';
import { PPPoE } from '../pages/pppoe-with-link';
import { PPPExportActions } from '../../features/pppoe/ppp-export-actions';
import {
  pppCatalogAPI,
  pppoeAPI as api,
  pppoeReadAPI as read,
  deviceMonitoringAPI as monitoring,
  pppoeDiagnosticAPI as diagnostic,
} from '../../platform/wails/presentation';
import type { Device } from '../../features/equipment/equipment-api';
import type { PPResult } from '../../platform/wails/presentation';

vi.mock('../../platform/wails/presentation', async () =>
  (await import('../../shared/testing/presentation-mock')).presentationMock({}),
);
const response = (data: PPResult['data'] = { total: 0 }): PPResult => ({
  code: 'OK',
  profile_id: 'company',
  activation_id: 'active',
  data,
});
const device = {
  id: 'synthetic',
  name: 'Synthetic',
  revision: 1,
  active: true,
  fingerprint: 'pinned',
} as Device;
beforeEach(() => {
  vi.resetAllMocks();
  vi.mocked(monitoring.current).mockResolvedValue(response());
  vi.mocked(diagnostic.current).mockResolvedValue(response());
  vi.mocked(diagnostic.list).mockResolvedValue(response());
  vi.mocked(read.cancel).mockResolvedValue(response());
  vi.mocked(read.cancelOperation).mockResolvedValue(response());
  vi.mocked(api.current).mockResolvedValue(response());
  vi.mocked(api.groups).mockResolvedValue(response());
  vi.mocked(api.list).mockResolvedValue(response());
  vi.mocked(api.exportOperational).mockResolvedValue('OK');
  vi.mocked(pppCatalogAPI.export).mockResolvedValue('OK');
});
it('keeps PII notice off screen and confirms operational CSV in dialog', async () => {
  vi.mocked(api.current).mockResolvedValue(
    response({
      total: 0,
      current: {
        observation_id: 'synthetic',
        count: 0,
        provenance: { ended_at: '2026-11-05T10:00:00Z' },
        quality: { status: 'complete' },
      },
    }),
  );
  render(
    <PPPoE
      profile="company"
      activation="active"
      device={device}
      back={vi.fn()}
    />,
  );
  const exportBtn = await screen.findByRole('button', {
    name: 'Exportar CSV operacional',
  });
  expect(
    screen.queryByText(/O arquivo contém dados identificáveis/),
  ).not.toBeInTheDocument();
  expect(
    screen.queryByText(/Lista relida a cada 60 s/),
  ).not.toBeInTheDocument();
  fireEvent.click(exportBtn);
  const dialog = await screen.findByRole('dialog', { name: 'Exportar CSV?' });
  expect(
    within(dialog).getByText(
      'O arquivo contém dados identificáveis de assinantes: login, nome, IP e Caller ID.',
    ),
  ).toBeVisible();
  expect(
    within(dialog).getByText('Para compartilhar, use o JSON sanitizado.'),
  ).toBeVisible();
  fireEvent.click(within(dialog).getByRole('button', { name: 'Cancelar' }));
  expect(
    screen.queryByRole('dialog', { name: 'Exportar CSV?' }),
  ).not.toBeInTheDocument();
  expect(api.exportOperational).not.toHaveBeenCalled();

  fireEvent.click(exportBtn);
  const confirmDialog = await screen.findByRole('dialog', {
    name: 'Exportar CSV?',
  });
  fireEvent.click(
    within(confirmDialog).getByRole('button', { name: 'Exportar CSV' }),
  );
  await waitFor(() =>
    expect(api.exportOperational).toHaveBeenCalledWith(
      'company',
      'active',
      device.id,
      'synthetic',
    ),
  );
});

it('confirms CSV in PPP menu export actions without calling export before confirmation', async () => {
  render(
    <PPPExportActions
      profile="company"
      activation="active"
      counts={{ ONLINE: 2, OFFLINE: 1, BLOCKED: 1 }}
    />,
  );
  expect(screen.getByText(/\(1 bloqueados\)/)).toBeVisible();
  fireEvent.click(screen.getByRole('button', { name: 'Exportar CSV' }));
  const dialog = await screen.findByRole('dialog', { name: 'Exportar CSV?' });
  expect(pppCatalogAPI.export).not.toHaveBeenCalled();
  fireEvent.click(within(dialog).getByRole('button', { name: 'Exportar CSV' }));
  await waitFor(() =>
    expect(pppCatalogAPI.export).toHaveBeenCalledWith(
      'company',
      'active',
      'csv',
    ),
  );
});
