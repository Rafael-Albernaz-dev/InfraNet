import { fireEvent, render, screen, within } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import {
  deviceLogAPI,
  eventsAPI,
  pppoeAPI,
} from '../../platform/wails/presentation';
import {
  sessionDevice as concentrator,
  sessionRows as rows,
} from '../../shared/testing/session-account-fixture';
import { RadioTransports } from '../../features/equipment/radio-contract';
import type { Device } from '../../features/equipment/equipment-api';
import { EventsView } from '../../features/monitoring/events-view';
import { PPPHistoryPanel } from '../../features/pppoe/ppp-history-panel';
import { DeviceLogTab } from '../../features/equipment/device-log-tab';
import { DeviceAvailability } from '../../features/monitoring/device-availability';

vi.mock('../../platform/wails/presentation', async (importOriginal) =>
  (await import('../../shared/testing/presentation-mock')).presentationMock(
    {},
    Object.fromEntries(
      Object.entries(
        await importOriginal<Record<string, Record<string, unknown>>>(),
      ).filter(
        ([name]) => !['deviceLogAPI', 'eventsAPI', 'pppoeAPI'].includes(name),
      ),
    ),
  ),
);

const now = new Date().toISOString();
const devices: Device[] = [{ ...concentrator } as Device];

async function testOwnLogsFilter() {
  vi.mocked(deviceLogAPI.list).mockResolvedValue({
    code: 'OK',
    profile_id: 'company',
    activation_id: 'act',
    data: {
      rows: [
        {
          at: now,
          last_at: now,
          category: 'access',
          severity: 'info',
          message: 'user infranet logged in from 192.0.2.5 via ssh',
          event: 'DEVICE_ACCESS',
          repeat: 1,
          own: true,
        },
        {
          at: now,
          last_at: now,
          category: 'access',
          severity: 'info',
          message: 'user suporte logged in from 198.51.100.9 via winbox',
          event: 'DEVICE_ACCESS',
          repeat: 1,
          own: false,
        },
      ],
      total: 2,
    },
  });
  render(
    <DeviceLogTab
      profile="company"
      activation="act"
      device={devices[0]}
      connected
    />,
  );
  expect(await screen.findByText(/user suporte logged in/)).toBeVisible();
  expect(screen.queryByText(/user infranet logged in/)).not.toBeInTheDocument();
  expect(
    screen.getByText(
      /1 linha oculta pelo Mostrar: Acessos do próprio InfraNet \(1\)/,
    ),
  ).toBeVisible();

  fireEvent.click(screen.getByRole('button', { name: 'Mostrar' }));
  fireEvent.click(
    within(screen.getByRole('menu', { name: 'Mostrar' })).getByRole(
      'checkbox',
      { name: /Acessos do próprio InfraNet/i },
    ),
  );
  expect(screen.getByText(/user infranet logged in/)).toBeVisible();
}

async function testEventsAndHistoryShowFilter() {
  vi.mocked(eventsAPI.list).mockResolvedValue({
    code: 'OK',
    profile_id: 'company',
    activation_id: 'act',
    data: {
      rows: [
        {
          device_id: 'ccr-1',
          device: 'CCR-CENTRO',
          kind: 'OFFLINE',
          subject: '',
          started_at: now,
          ended_at: now,
          before: '',
          after: '',
          reason: '',
          source: 'collector',
        },
        {
          device_id: 'ccr-1',
          device: 'CCR-CENTRO',
          kind: 'DEVICE_ACCESS',
          subject: 'admin',
          started_at: now,
          ended_at: '',
          before: '',
          after: RadioTransports.ssh,
          reason: '',
          source: 'router_log',
        },
      ],
      total: 2,
    },
  });
  const eventsView = render(
    <EventsView
      profile="company"
      activation="act"
      connected
      openEquipment={vi.fn()}
    />,
  );
  await screen.findByText('OFFLINE', { selector: 'span' });
  fireEvent.click(screen.getByRole('button', { name: 'Mostrar' }));
  fireEvent.click(
    within(screen.getByRole('menu', { name: 'Mostrar' })).getByRole(
      'checkbox',
      { name: /Quedas e voltas/i },
    ),
  );
  expect(screen.queryByRole('cell', { name: 'OFFLINE' })).toBeNull();
  expect(
    screen.getByRole('cell', { name: 'Acesso ao equipamento' }),
  ).toBeVisible();
  eventsView.unmount();

  vi.mocked(pppoeAPI.history).mockResolvedValue({
    code: 'OK',
    profile_id: 'company',
    activation_id: 'act',
    data: {
      history: [
        {
          id: 1,
          device_id: 'ccr-1',
          login: 'cli-req',
          disconnected_at: now,
          reason: 'Pedido do cliente',
          outage_seconds: 180,
          still_out: false,
          row: { ...rows[0], login: 'cli-req' },
        },
        {
          id: 2,
          device_id: 'ccr-1',
          login: 'cli-curto',
          disconnected_at: now,
          reason: 'Perda de enlace',
          outage_seconds: 25,
          still_out: false,
          row: { ...rows[0], login: 'cli-curto' },
        },
      ],
      total: 2,
    },
  } as never);
  render(
    <PPPHistoryPanel profile="company" activation="act" devices={devices} />,
  );
  await screen.findByText('cli-req');
  fireEvent.click(screen.getByRole('button', { name: 'Mostrar' }));
  fireEvent.click(
    within(screen.getByRole('menu', { name: 'Mostrar' })).getByRole(
      'checkbox',
      { name: /Saída pedida pelo cliente/i },
    ),
  );
  expect(screen.queryByText('cli-req')).toBeNull();
  expect(screen.getByText('cli-curto')).toBeVisible();
}

describe('Mostrar filters and device availability stops', () => {
  beforeEach(() => {
    vi.resetAllMocks();
    localStorage.clear();
  });

  it('hides own InfraNet access logs by default', testOwnLogsFilter);
  it(
    'filters EventsView and PPPHistoryPanel using Mostrar',
    testEventsAndHistoryShowFilter,
  );

  it('builds Paradas em 30 dias in DeviceAvailability from stored events', async () => {
    vi.mocked(eventsAPI.list).mockResolvedValue({
      code: 'OK',
      profile_id: 'company',
      activation_id: 'act',
      data: {
        rows: [
          {
            device_id: 'ccr-1',
            device: 'CCR-CENTRO',
            kind: 'OFFLINE',
            subject: '',
            started_at: '2026-11-19T14:05:00Z',
            ended_at: '2026-11-19T14:11:00Z',
            before: '',
            after: '',
            reason: 'Sem resposta ao ping',
            source: 'collector',
          },
        ],
        total: 1,
      },
    });
    render(
      <DeviceAvailability
        profile="company"
        activation="act"
        device={devices[0]}
      />,
    );
    expect(await screen.findByText('Paradas em 30 dias')).toBeVisible();
    expect(screen.getByText(/6 min ·/)).toBeVisible();
    expect(screen.getByText('Sem resposta ao ping')).toBeVisible();
  });
});
