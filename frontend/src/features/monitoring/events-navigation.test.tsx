import { fireEvent, render, screen, within } from '@testing-library/react';
import { describe, expect, vi, it } from 'vitest';
import {
  access,
  equipmentAPI,
  eventsAPI,
  type EventRow,
  type EventsResult,
  type Result,
} from '../../platform/wails/presentation';
import App from '../../app/App';
import { RadioTransports } from '../equipment/radio-contract';
import type { Device } from '../equipment/equipment-api';

vi.mock('../../platform/wails/presentation', async () =>
  (await import('../../shared/testing/presentation-mock')).presentationMock(),
);

function makeRow(overrides: Partial<EventRow> = {}): EventRow {
  return {
    device_id: 'dev-ccr',
    device: 'CCR-CENTRO',
    kind: 'OFFLINE',
    subject: '',
    started_at: '2026-11-19T14:00:00Z',
    ended_at: '2026-11-19T14:06:00Z',
    before: '',
    after: '',
    reason: '',
    source: 'collector',
    ...overrides,
  };
}

function okEvents(
  rows: EventRow[],
  extra: Partial<NonNullable<EventsResult['data']>> = {},
): EventsResult {
  return {
    code: 'OK',
    profile_id: 'company-1',
    activation_id: 'act-1',
    data: {
      rows,
      total: rows.length,
      at: new Date().toISOString(),
      devices: [
        { id: 'dev-ccr', name: 'CCR-CENTRO' },
        { id: 'dev-ap', name: 'AP-NORTE' },
      ],
      ...extra,
    },
  };
}

const accountSnapshot: Result = {
  code: 'OK',
  request_id: 'req-1',
  instance_id: 'inst-1',
  activation_id: 'act-1',
  profile_id: 'company-1',
  heartbeat: 1,
  setup: false,
  authenticated: true,
  name: 'Operador',
  theme: 'light',
  recovery: '',
  companies: [{ id: 'company-1', name: 'Empresa Exemplo' }],
};

const sampleDevice = {
  id: 'dev-ccr',
  name: 'CCR-CENTRO',
  role: 'concentrator',
  address: '192.0.2.10',
  port: 22,
  transport: RadioTransports.ssh,
  revision: 1,
  active: true,
} as Device;

describe('App navigation to Eventos', () => {
  it('opens an event from the list and keeps the equipment link', async () => {
    vi.mocked(access.status).mockResolvedValue(accountSnapshot);
    vi.mocked(access.selectCompany).mockResolvedValue(accountSnapshot);
    vi.mocked(access.getBrand).mockResolvedValue({
      ...accountSnapshot,
      brand: { name: '', logo: '', accent: 'teal' },
    });
    const eqReply = {
      code: 'OK',
      profile_id: 'company-1',
      activation_id: 'act-1',
      data: {
        devices: [sampleDevice],
        device: sampleDevice,
        credentials: [],
        next_cursor: 0,
        total_devices: 1,
        vault_available: true,
      },
    };
    vi.mocked(equipmentAPI.list).mockResolvedValue(eqReply);
    vi.mocked(equipmentAPI.get).mockResolvedValue(eqReply);
    vi.mocked(eventsAPI.list).mockResolvedValue(
      okEvents([
        makeRow({
          event_id: 'evento-teste',
          device_id: 'dev-ccr',
          device: 'CCR-CENTRO',
          kind: 'OFFLINE',
          severity: 'medium',
          state: 'closed',
        }),
      ]),
    );
    render(<App />);
    fireEvent.doubleClick(await screen.findByText('Empresa Exemplo'));
    await screen.findByRole('heading', { name: 'Visão geral' });
    const menu = screen.getByRole('navigation', { name: 'Menu' });
    fireEvent.click(within(menu).getByRole('link', { name: 'Eventos' }));
    expect(
      await screen.findByRole('heading', { name: 'Eventos gerais' }),
    ).toBeVisible();
    const win = screen.getByRole('main').ownerDocument.defaultView!;
    expect(win.location.hash).toBe('#eventos');
    expect(screen.getByRole('navigation', { name: 'Navegação' })).toBeVisible();
    const event = await screen.findByText('Sem resposta ao ping');
    fireEvent.doubleClick(event);
    expect(await screen.findByText('Não encontrada')).toBeVisible();
    fireEvent.click(await screen.findByRole('link', { name: 'CCR-CENTRO' }));

    expect(
      await screen.findByRole('region', { name: 'Ficha do equipamento' }),
    ).toBeVisible();
    win.location.hash = '#eventos';
    fireEvent(win, new Event('hashchange'));
    expect(
      await screen.findByRole('heading', { name: 'Eventos gerais' }),
    ).toBeVisible();
  });
});
