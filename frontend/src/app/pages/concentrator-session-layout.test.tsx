import { fireEvent, render, screen } from '@testing-library/react';
import { beforeEach, expect, it, vi } from 'vitest';
import {
  deviceLogAPI,
  pppoeAPI,
  type PPRow,
} from '../../platform/wails/presentation';
import { PPPoESessionDetail } from '../../features/pppoe/pppoe-session-screen';
import { ConcentratorIPTab, ConcentratorSistemaTab } from './concentrator-tabs';
import type { Props } from './equipment-detail';
import { device } from '../../shared/testing/equipment-test-fixture';
import { resetEquipmentMocks } from '../../shared/testing/equipment-setup';

vi.mock('../../platform/wails/presentation', async () =>
  (await import('../../shared/testing/presentation-mock')).presentationMock({}),
);

beforeEach(() => {
  resetEquipmentMocks();
  vi.mocked(deviceLogAPI.list).mockResolvedValue({
    code: 'OK',
    profile_id: 'company',
    activation_id: 'active',
    data: {
      rows: [
        {
          device_id: 'dev-1',
          device: 'CCR-CENTRO',
          at: '2026-11-24T12:00:00Z',
          last_at: '2026-11-24T12:00:00Z',
          category: 'ppp',
          severity: 'info',
          message: 'cliente-0001 logged in, 198.51.100.10',
          event: '',
          repeat: 1,
        },
      ],
      total: 1,
    },
  });
  vi.mocked(pppoeAPI.history).mockResolvedValue({
    code: 'OK',
    profile_id: 'company',
    activation_id: 'active',
    data: {
      total: 1,
      history: [
        {
          id: 1,
          device_id: 'dev-1',
          login: 'cliente-0001',
          kind: 'session',
          connected_at: '2026-11-24T10:00:00Z',
          disconnected_at: '2026-11-24T11:00:00Z',
          reason: 'A CPE parou de responder',
          row: {
            row_id: 'r1',
            remote_id: '*1',
            session_id: 's1',
            login: 'cliente-0001',
            address: '198.51.100.10',
            caller_id: '02:00:5E:00:00:01',
            uptime: { min: 3600, max: 3600, known: true },
            duplicates: 1,
          },
        },
      ],
    },
  });
});

const sampleRow: PPRow = {
  row_id: 'r1',
  remote_id: '*1',
  session_id: 's1',
  login: 'cliente-0001',
  client: 'Cliente 0001',
  address: '198.51.100.10',
  caller_id: '02:00:5E:00:00:01',
  state: 'ONLINE',
  uptime: { min: 3600, max: 3600, known: true },
  duplicates: 1,
  context: {
    association: 'associated',
    service: 'service14',
    interface: '<pppoe-cliente-0001>',
    vlan: 1005,
    profile: 'Plano 100M',
    download_limit: '100M',
    upload_limit: '20M',
  },
};

it('renders Session Summary with PPP log table automatically with a link to the full Log PPP and without invented numbers', async () => {
  const noopRef = { current: null };
  const intentRef = { current: 0 };
  render(
    <PPPoESessionDetail
      profile="company"
      activation="active"
      device={device}
      selected={sampleRow}
      current={{
        observation_id: 'obs-1',
        count: 1,
        provenance: { ended_at: '2026-11-24T12:00:00Z' },
        quality: { status: 'complete' },
      }}
      disabled={false}
      detailTab="information"
      setDetailTab={() => {}}
      detailHeadingRef={noopRef}
      detailTriggerRef={noopRef}
      detailIntentRef={intentRef}
      select={() => {}}
      back={() => {}}
      embedded
    />,
  );
  expect(
    await screen.findByText('cliente-0001 logged in, 198.51.100.10'),
  ).toBeVisible();
  expect(deviceLogAPI.list).toHaveBeenCalledWith(
    'company',
    'active',
    expect.objectContaining({
      device_id: device.id,
      category: 'ppp',
      login: 'cliente-0001',
    }),
  );
  expect(pppoeAPI.history).toHaveBeenCalledWith(
    'company',
    'active',
    device.id,
    'cliente-0001',
    '',
    7,
    '',
  );
  expect(
    screen.getByRole('button', { name: 'Ver o log PPP completo' }),
  ).toBeVisible();
  expect(screen.queryByText(/212 GB/)).not.toBeInTheDocument();
  expect(
    screen.getByRole('heading', { level: 2, name: /cliente-0001/ }),
  ).toBeVisible();
});

it('passes the concentrator access state to Sistema and IP sub-tabs', () => {
  const stub = {
    profile: 'company',
    activation: 'active',
    selected: { ...device, role: 'concentrator', credential_id: '' },
    connected: true,
    locked: false,
    vault: true,
    busy: false,
  } as unknown as Props;
  const { rerender } = render(
    <ConcentratorSistemaTab p={stub} subTab="Recursos" onSubTab={() => {}} />,
  );
  expect(screen.getByText('Selecione uma credencial em Acesso.')).toBeVisible();
  expect(screen.queryByText(/512 MiB/)).not.toBeInTheDocument();

  const onSub = vi.fn();
  rerender(<ConcentratorIPTab p={stub} subTab="Serviços" onSubTab={onSub} />);
  expect(screen.getByText('Selecione uma credencial em Acesso.')).toBeVisible();
  fireEvent.click(screen.getByRole('tab', { name: 'Rotas' }));
  expect(onSub).toHaveBeenCalledWith('Rotas');
});
