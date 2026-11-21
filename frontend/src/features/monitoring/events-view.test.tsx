import {
  act,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import {
  access,
  equipmentAPI,
  eventsAPI,
  type EventRow,
  type EventsResult,
  type Result,
} from '../../platform/wails/presentation';
import { EventsView } from './events-view';
import { EVENT_KIND_OPTIONS, EVENTS_FOOTER } from './events-format';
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

function logRow(kind: string, overrides: Partial<EventRow> = {}): EventRow {
  return makeRow({ kind, ended_at: '', source: 'router_log', ...overrides });
}

function renderEvents(openEquipment: (id: string) => void = () => {}) {
  return render(
    <EventsView
      profile="company-1"
      activation="act-1"
      connected
      openEquipment={openEquipment}
    />,
  );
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

const ALL_KIND_ROWS: EventRow[] = [
  makeRow({
    device_id: 'dev-ap',
    device: 'AP-SUL',
    kind: 'OFFLINE',
    started_at: '2026-11-18T22:47:00Z',
    ended_at: '2026-11-19T13:59:00Z',
  }),
  makeRow({
    kind: 'PPP_SESSION',
    subject: 'cliente-0007',
    started_at: '2026-11-19T13:59:00Z',
    ended_at: '2026-11-19T14:02:00Z',
    reason: 'A CPE parou de responder',
    source: 'router_log',
  }),
  makeRow({ kind: 'PPP_SESSION', subject: 'cliente-sem-motivo', reason: '' }),
  makeRow({
    kind: 'PORT_DOWN',
    subject: 'l2tp-out-erp',
    started_at: '2026-11-19T13:50:00Z',
    ended_at: '2026-11-19T13:50:34Z',
    source: 'router_log',
  }),
  makeRow({ kind: 'PORT_UP', subject: 'ether7', after: '1Gbps', ended_at: '' }),
  makeRow({
    kind: 'PORT_SPEED',
    subject: 'ether7-switch',
    before: '1 Gbps',
    after: '100 Mbps',
    ended_at: '',
  }),
  makeRow({
    device_id: 'dev-ap',
    device: 'AP-NORTE',
    kind: 'AP_CLIENTS_LOST',
    subject: 'wlan1',
    before: '18',
    after: '4',
  }),
  makeRow({
    device_id: 'dev-ap',
    device: 'AP-NORTE',
    kind: 'AP_CHANGED',
    subject: 'cliente-0021',
    before: 'AP-NORTE',
    after: 'AP-SUL',
    ended_at: '',
  }),
  makeRow({
    device_id: '',
    device: '',
    kind: 'NO_NETWORK',
    subject: 'ppp0',
    reason: 'vpn_down',
  }),
  makeRow({
    device_id: '',
    device: '',
    kind: 'NO_EDGE_ACCESS',
    reason: 'edge_silent',
    ended_at: '',
  }),
  makeRow({
    kind: 'WALLET_REMOVED',
    subject: 'cliente-0081',
    ended_at: '',
    source: 'inferred',
  }),
  makeRow({ kind: 'FIRMWARE', before: '7.14.2', after: '7.14.3' }),
  makeRow({ kind: 'IDENTITY', before: 'CCR-OLD', after: 'CCR-CENTRO' }),
  makeRow({ kind: 'MODEL', before: 'CCR1009', after: 'CCR2004' }),
  makeRow({ kind: 'REBOOT', ended_at: '' }),
  makeRow({ kind: 'REPLACED', ended_at: '' }),
  makeRow({ kind: 'PORT_CHANGE', ended_at: '' }),
  makeRow({ kind: 'COLLECTION_GAP', ended_at: '' }),
  makeRow({ kind: 'LOG_GAP', ended_at: '', source: 'router_log' }),
];

const LOG_EVENT_ROWS: EventRow[] = [
  logRow('LOGIN_FAILURE', {
    subject: 'erp via api',
    started_at: '2026-11-17T18:55:00Z',
    ended_at: '2026-11-19T13:50:00Z',
    count: 546,
  }),
  logRow('DEVICE_ACCESS', {
    subject: 'admin',
    before: '192.0.2.10',
    after: 'winbox',
  }),
  logRow('CONFIG_CHANGE', {
    subject: 'script:erp',
    after: 'added=31 removed=54 changed=2',
    count: 87,
  }),
  logRow('RADIUS_FALLBACK', {
    subject: '192.0.2.1',
    after: 'ligou=55 desligou=0',
    count: 55,
  }),
  logRow('SCRIPT_ERROR', { after: 'failure: secret exists', count: 3 }),
  logRow('VPN_DOWN', {
    subject: 'VPN-ERP',
    after: 'peer is not responding',
    count: 17,
  }),
  logRow('PORT_COLLISION', { subject: 'ether1', count: 730 }),
  logRow('WIRELESS_DROP', {
    subject: '02:00:5E:00:00:21',
    before: 'extensive data loss',
    after: '-78',
  }),
  logRow('POWER_REBOOT'),
];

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

beforeEach(() => {
  vi.resetAllMocks();
});

afterEach(() => {
  vi.useRealTimers();
});

describe('EventsView formatting and actions', () => {
  it('renders all event kinds with exact labels, details, sources, durations, red OFFLINE and equipment links', async () => {
    vi.mocked(eventsAPI.list).mockResolvedValue(okEvents(ALL_KIND_ROWS));
    const openEquipment = vi.fn();
    renderEvents(openEquipment);
    expect(await screen.findByText('Sem resposta ao ping')).toBeVisible();
    const table = within(screen.getByRole('table'));
    expect(table.getByText('OFFLINE')).toHaveClass('st-off');
    for (const expected of [
      '15 h 12 min',
      'A CPE parou de responder',
      'Não informado nesta leitura',
      'Link caiu',
      '34 s',
      'Link subiu (1Gbps)',
      'Velocidade 1 Gbps → 100 Mbps',
      '14 de 18 clientes saíram em 2 min',
      'AP-NORTE → AP-SUL',
      'Conexão VPN (ppp0) desligada neste computador.',
      'Nenhum roteador de borda responde.',
      'Cadastro removido do roteador',
      '7.14.2 → 7.14.3',
      'CCR-OLD → CCR-CENTRO',
      'CCR1009 → CCR2004',
      'Tempo ligado voltou a zero',
      'Número de série mudou',
      'Lacuna de coleta',
      'Log incompleto',
      'inferido',
    ]) {
      expect(table.getByText(expected)).toBeVisible();
    }
    expect(screen.getByText(EVENTS_FOOTER)).toBeVisible();
    expect(table.getAllByText('log do roteador').length).toBeGreaterThan(0);
    fireEvent.click(table.getAllByRole('button', { name: 'AP-SUL' })[0]);
    expect(openEquipment).toHaveBeenCalledWith('dev-ap');
  });
});

describe('EventsView router log kinds', () => {
  it('renders the 8 router log event kinds with repeat counts and excludes Queda massiva and Anomalia', async () => {
    vi.mocked(eventsAPI.list).mockResolvedValue(okEvents(LOG_EVENT_ROWS));
    renderEvents();
    expect(
      await screen.findByText('Entrou de 192.0.2.10 pelo WinBox'),
    ).toBeVisible();
    const table = within(screen.getByRole('table'));
    for (const text of [
      'Falha de login',
      'Acesso ao equipamento',
      'Mudança de configuração',
      '31 adicionados, 54 removidos, 2 trocados',
      'Contingência do RADIUS',
      'Ligou 55 cadastros locais · desligou 0',
      'Erro de script',
      'failure: secret exists · 3 vezes',
      'VPN caiu',
      'O outro lado parou de responder · 17 vezes',
      'Porta com colisão',
      'Colisão tardia, duplex errado? · 730 vezes',
      'CPE caiu do rádio',
      'Perda de dados extensa · sinal -78 dBm',
      'Reinício por falta de energia',
      'Provável falta de energia',
    ]) {
      expect(table.getByText(text)).toBeVisible();
    }
    expect(table.getByText(/Senha recusada · 546 vezes desde /)).toBeVisible();
    const labels = EVENT_KIND_OPTIONS.map((o) => o.label);
    const values = EVENT_KIND_OPTIONS.map((o) => o.value);
    expect(labels).not.toContain('Queda massiva');
    expect(labels).not.toContain('Anomalia');
    expect(values).not.toContain('MASS_OUTAGE');
    expect(values).not.toContain('ANOMALY');
    expect(EVENTS_FOOTER).not.toMatch(/Queda massiva|Anomalia/i);
  });
});

describe('EventsView period, filters and 600-event pagination', () => {
  it('queries backend when changing period and filters', async () => {
    const initialRows = [
      makeRow({ kind: 'OFFLINE', device_id: 'dev-ccr', device: 'CCR-CENTRO' }),
      makeRow({
        kind: 'PORT_DOWN',
        device_id: 'dev-ap',
        device: 'AP-NORTE',
        subject: 'ether1',
        source: 'router_log',
      }),
    ];
    vi.mocked(eventsAPI.list).mockResolvedValue(okEvents(initialRows));
    renderEvents();
    await screen.findByText('Sem resposta ao ping');
    expect(eventsAPI.list).toHaveBeenLastCalledWith('company-1', 'act-1', {
      period: '24h',
      limit: 500,
    });
    fireEvent.change(screen.getByRole('combobox', { name: 'Período' }), {
      target: { value: '30d' },
    });
    await waitFor(() =>
      expect(eventsAPI.list).toHaveBeenLastCalledWith('company-1', 'act-1', {
        period: '30d',
        limit: 500,
      }),
    );
    fireEvent.change(screen.getByRole('combobox', { name: 'Tipo' }), {
      target: { value: 'PORT' },
    });
    fireEvent.change(screen.getByRole('combobox', { name: 'Equipamento' }), {
      target: { value: 'dev-ap' },
    });
    fireEvent.change(screen.getByRole('combobox', { name: 'Fonte' }), {
      target: { value: 'router_log' },
    });
    await waitFor(() =>
      expect(eventsAPI.list).toHaveBeenLastCalledWith('company-1', 'act-1', {
        period: '30d',
        kind: 'PORT',
        device_id: 'dev-ap',
        source: 'router_log',
        limit: 500,
      }),
    );
  });

  it('opens 600 events as a 500-event page with working filters and older-page navigation', async () => {
    const allRows: EventRow[] = Array.from({ length: 600 }, (_, i) =>
      makeRow({
        device_id: i % 2 === 0 ? 'dev-ccr' : 'dev-ap',
        device: i % 2 === 0 ? 'CCR-CENTRO' : 'AP-NORTE',
        kind: i % 3 === 0 ? 'OFFLINE' : 'PPP_SESSION',
        subject: `cliente-${String(i + 1).padStart(4, '0')}`,
        started_at: new Date(
          Date.UTC(2026, 10, 19, 14, 0, 0) - i * 60_000,
        ).toISOString(),
        ended_at: new Date(
          Date.UTC(2026, 10, 19, 14, 1, 0) - i * 60_000,
        ).toISOString(),
        reason: 'A CPE parou de responder',
        source: i % 3 === 0 ? 'collector' : 'router_log',
      }),
    );
    vi.mocked(eventsAPI.list).mockImplementation(async (_p, _a, input) => {
      const offset = input.offset || 0;
      const limit = Math.min(input.limit || 500, 500);
      const filtered = allRows.filter((row) => {
        if (input.kind && row.kind !== input.kind) return false;
        if (input.device_id && row.device_id !== input.device_id) return false;
        if (input.source && row.source !== input.source) return false;
        return true;
      });
      const slice = filtered.slice(offset, offset + limit);
      return okEvents(slice, {
        total: filtered.length,
        more: offset + slice.length < filtered.length,
      });
    });
    renderEvents();
    expect(
      await screen.findByText(/Mostrando 1–500 de 600 eventos/),
    ).toBeVisible();
    expect(screen.getByText('500 linhas')).toBeVisible();
    expect(screen.getByText('Página 1 de 10')).toBeVisible();
    expect(screen.getAllByRole('row')).toHaveLength(51);
    fireEvent.click(screen.getByRole('button', { name: 'Mais antigos' }));
    expect(
      await screen.findByText(/Mostrando 501–600 de 600 eventos/),
    ).toBeVisible();
    expect(screen.getByText('100 linhas')).toBeVisible();
    fireEvent.change(screen.getByRole('combobox', { name: 'Tipo' }), {
      target: { value: 'OFFLINE' },
    });
    await waitFor(() => expect(screen.getByText('200 linhas')).toBeVisible());
    expect(eventsAPI.list).toHaveBeenLastCalledWith('company-1', 'act-1', {
      period: '24h',
      kind: 'OFFLINE',
      limit: 500,
    });
  });
});

describe('EventsView live refresh, empty and error states', () => {
  it('auto-refreshes without flickering to loading state and stops polling on unmount', async () => {
    vi.useFakeTimers();
    let count = 0;
    vi.mocked(eventsAPI.list).mockImplementation(async () => {
      count += 1;
      return okEvents([
        makeRow({
          kind: 'PPP_SESSION',
          subject: `cliente-rodada-${count}`,
          reason: 'A CPE encerrou a conexão',
          source: 'router_log',
        }),
      ]);
    });
    const view = renderEvents();
    await act(async () => {});
    expect(screen.getByText('cliente-rodada-1')).toBeVisible();
    expect(screen.queryByLabelText('Carregando')).not.toBeInTheDocument();
    await act(async () => {
      await vi.advanceTimersByTimeAsync(10_000);
    });
    expect(screen.getByText('cliente-rodada-2')).toBeVisible();
    expect(screen.queryByLabelText('Carregando')).not.toBeInTheDocument();
    view.unmount();
    const callsAfterUnmount = vi.mocked(eventsAPI.list).mock.calls.length;
    await act(async () => {
      await vi.advanceTimersByTimeAsync(20_000);
    });
    expect(eventsAPI.list).toHaveBeenCalledTimes(callsAfterUnmount);
  });

  it('shows empty state without filters and retries after a backend error', async () => {
    vi.mocked(eventsAPI.list)
      .mockResolvedValueOnce({
        code: 'SERVICE_UNAVAILABLE',
        profile_id: 'company-1',
        activation_id: 'act-1',
      })
      .mockResolvedValueOnce(okEvents([]));
    renderEvents();
    expect(
      await screen.findByText('Não foi possível carregar os eventos.'),
    ).toBeVisible();
    fireEvent.click(screen.getByRole('button', { name: 'Tentar novamente' }));
    expect(
      await screen.findByText('Nenhum evento encontrado neste período.'),
    ).toBeVisible();
  });
});

describe('App navigation to Eventos', () => {
  it('navigates via sidebar and #eventos hash and opens the equipment sheet from a row', async () => {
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
          device_id: 'dev-ccr',
          device: 'CCR-CENTRO',
          kind: 'OFFLINE',
        }),
      ]),
    );
    render(<App />);
    fireEvent.click(await screen.findByText('Empresa Exemplo'));
    await screen.findByRole('heading', { name: 'Visão geral' });
    const menu = screen.getByRole('navigation', { name: 'Menu' });
    fireEvent.click(within(menu).getByRole('link', { name: 'Eventos' }));
    expect(
      await screen.findByRole('heading', { name: 'Eventos' }),
    ).toBeVisible();
    const win = screen.getByRole('main').ownerDocument.defaultView!;
    expect(win.location.hash).toBe('#eventos');
    expect(
      screen.getByRole('navigation', { name: 'Caminho' }),
    ).toHaveTextContent('Eventos');
    fireEvent.click(await screen.findByRole('button', { name: 'CCR-CENTRO' }));
    expect(
      await screen.findByRole('region', { name: 'Ficha do equipamento' }),
    ).toBeVisible();
    win.location.hash = '#eventos';
    fireEvent(win, new Event('hashchange'));
    expect(
      await screen.findByRole('heading', { name: 'Eventos' }),
    ).toBeVisible();
  });
});
