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
  eventsAPI,
  type EventRow,
  type EventsResult,
} from '../../platform/wails/presentation';
import { EventsView } from './events-view';
import { EVENT_KIND_OPTIONS, EVENTS_FOOTER } from './events-format';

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

beforeEach(() => {
  vi.resetAllMocks();
});

afterEach(() => {
  vi.useRealTimers();
});

describe('EventsView formatting and actions', () => {
  it('renders event labels, details, durations, red OFFLINE and equipment links', async () => {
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
    ]) {
      expect(table.getByText(expected)).toBeVisible();
    }
    expect(
      screen.getByRole('button', {
        name: `Sobre este bloco: ${EVENTS_FOOTER}`,
      }),
    ).toBeVisible();
    expect(
      table.queryByRole('columnheader', { name: 'Fonte' }),
    ).not.toBeInTheDocument();
    fireEvent.click(table.getByRole('link', { name: 'AP-SUL' }));
    expect(openEquipment).toHaveBeenCalledWith('dev-ap');
  });
});

describe('EventsView router log kinds', () => {
  it('renders router log details and offers the collected event types', async () => {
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
    expect(labels).toContain('Queda massiva');
    expect(values).toContain('BURST');
    expect(values).not.toContain('MASS_OUTAGE');
    expect(values).toContain('ANOMALY');
    expect(EVENTS_FOOTER).not.toMatch(/Queda massiva|Anomalia/i);
  });
});

describe('Eventos gerais · Mostrar', () => {
  it('filtra os tipos de detector nos grupos da lista', async () => {
    vi.mocked(eventsAPI.list).mockResolvedValue(
      okEvents([
        makeRow({ kind: 'BURST' }),
        makeRow({ kind: 'CLIENT_FLAPPING' }),
        makeRow({ kind: 'CPU_HIGH' }),
        makeRow({ kind: 'PORT_FLAPPING' }),
        makeRow({ kind: 'LATENCY_HIGH' }),
        makeRow({ kind: 'PACKET_LOSS' }),
        makeRow({ kind: 'SECTOR_EMPTY' }),
        makeRow({ kind: 'AP_FULL' }),
        makeRow({ kind: 'PPP_AUTH_REFUSED' }),
        makeRow({ kind: 'CONFIG_CHANGED' }),
        makeRow({ kind: 'REPLACED' }),
      ]),
    );
    renderEvents();
    await screen.findByRole('cell', { name: 'Queda massiva' });
    fireEvent.click(screen.getByRole('button', { name: 'Mostrar' }));
    const menu = within(screen.getByRole('menu', { name: 'Mostrar' }));
    const groups = [
      [
        'Quedas e voltas',
        ['Queda massiva', 'Cliente caiu várias vezes', 'Setor sem clientes'],
      ],
      [
        'Saúde e anomalias',
        ['CPU alta', 'Porta oscilando', 'Latência alta', 'Perda de pacotes'],
      ],
      ['Clientes', ['Painel lotado']],
      ['Acessos e terminal', ['Senha PPPoE recusada']],
      ['Mudanças e reinícios', ['Configuração mudou de fato']],
      ['Outros', ['Equipamento substituído']],
    ] as const;
    for (const [name, labels] of groups) {
      const checkbox = menu.getByRole('checkbox', { name });
      fireEvent.click(checkbox);
      for (const label of labels)
        expect(
          screen.queryByRole('cell', { name: label }),
        ).not.toBeInTheDocument();
      fireEvent.click(checkbox);
      for (const label of labels)
        expect(screen.getByRole('cell', { name: label })).toBeVisible();
    }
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
      priority: ['critical', 'medium'],
    });
    fireEvent.change(screen.getByRole('combobox', { name: 'Período' }), {
      target: { value: '30d' },
    });
    await waitFor(() =>
      expect(eventsAPI.list).toHaveBeenLastCalledWith('company-1', 'act-1', {
        period: '30d',
        limit: 500,
        priority: ['critical', 'medium'],
      }),
    );
    fireEvent.change(screen.getByRole('combobox', { name: 'Tipo' }), {
      target: { value: 'PORT' },
    });
    fireEvent.change(screen.getByRole('combobox', { name: 'Equipamento' }), {
      target: { value: 'dev-ap' },
    });
    expect(
      screen.queryByRole('combobox', { name: 'Fonte' }),
    ).not.toBeInTheDocument();
    await waitFor(() =>
      expect(eventsAPI.list).toHaveBeenLastCalledWith('company-1', 'act-1', {
        period: '30d',
        kind: 'PORT',
        device_id: 'dev-ap',
        limit: 500,
        priority: ['critical', 'medium'],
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
      priority: ['critical', 'medium'],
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
      await screen.findByText(
        'Nenhum evento Crítico ou Médio nas últimas 24 h.',
      ),
    ).toBeVisible();
  });
});
