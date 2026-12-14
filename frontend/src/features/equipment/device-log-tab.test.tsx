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
  EquipmentDetailPane,
  type Props,
} from '../../app/pages/equipment-detail';
import {
  configAPI,
  deviceLogAPI,
  radioAPI,
  type DeviceLogResult,
  type LogRow,
} from '../../platform/wails/presentation';
import { DeviceLogTab } from './device-log-tab';
import { DEVICE_LOG_FOOTER, LOG_CATEGORIES } from './device-log-format';
import type { Device } from './equipment-api';
import { RadioCodes, RadioRoles, RadioTransports } from './radio-contract';

vi.mock('../../platform/wails/presentation', async () =>
  (await import('../../shared/testing/presentation-mock')).presentationMock(),
);

function makeDevice(role: string, id = 'dev-1', name = 'CCR-CENTRO'): Device {
  return {
    id,
    name,
    role,
    block: '',
    group_path: 'Torre Centro',
    active: true,
    address: '192.0.2.10',
    port: 22,
    transport: RadioTransports.ssh,
    revision: 1,
    fingerprint: 'saved',
    credential_id: 'cred-1',
  } as Device;
}

function makeDetailProps(device: Device): Props {
  return {
    profile: 'company-1',
    activation: 'act-1',
    selected: device,
    devices: [device],
    connected: true,
    vault: true,
    ready: true,
    busy: false,
    locked: false,
    displayNow: Date.now(),
    surfaceRef: { current: 0 },
    detailReadRef: { current: 0 },
    detailSurfaceRef: { current: null },
    setDetailOpen: vi.fn(),
    setJob: vi.fn(),
    startOperation: vi.fn(),
    openById: vi.fn(),
    openSession: vi.fn(),
    setSessionTarget: vi.fn(),
  } as unknown as Props;
}

function makeLogRow(overrides: Partial<LogRow> = {}): LogRow {
  return {
    at: '2026-11-19T14:02:11Z',
    last_at: '2026-11-19T14:02:11Z',
    category: 'ppp',
    severity: 'info',
    message: '<pppoe-cliente-0007>: terminating... - peer is not responding',
    event: 'PPP_SESSION',
    repeat: 1,
    ...overrides,
  };
}

function okLogs(
  rows: LogRow[],
  extra: Partial<NonNullable<DeviceLogResult['data']>> = {},
): DeviceLogResult {
  return {
    code: 'OK',
    profile_id: 'company-1',
    activation_id: 'act-1',
    data: {
      rows,
      total: rows.length,
      at: new Date().toISOString(),
      ...extra,
    },
  };
}

const SAMPLE_ROWS: LogRow[] = [
  makeLogRow(),
  makeLogRow({
    at: '2026-11-19T14:01:50Z',
    last_at: '2026-11-19T14:01:50Z',
    category: 'access',
    severity: 'error',
    message: 'login failure for user erp from 192.0.2.250 via api',
    event: 'LOGIN_FAILURE',
    repeat: 546,
  }),
  makeLogRow({
    at: '2026-11-19T13:59:02Z',
    last_at: '2026-11-19T13:59:02Z',
    category: 'interface',
    severity: 'warning',
    message: 'ether1 excessive or late collision, link duplex mismatch?',
    event: 'PORT_COLLISION',
    repeat: 730,
  }),
  makeLogRow({
    at: '2026-11-19T06:01:02Z',
    last_at: '2026-11-19T06:01:02Z',
    category: 'routing',
    severity: 'warning',
    message: 'ospf-instance-1 neighbor state change',
    event: '',
    repeat: 93,
  }),
];

beforeEach(() => {
  localStorage.clear();
  vi.resetAllMocks();
  vi.mocked(configAPI.list).mockResolvedValue({
    code: 'OK',
    data: {
      format: 'rsc',
      supported: false,
      busy: false,
      status: { at: '', code: 'OK', unchanged: false },
      versions: [],
    },
  });
  vi.mocked(radioAPI.current).mockResolvedValue({
    code: 'OK',
    profile_id: 'company-1',
    activation_id: 'act-1',
    data: { total: 0, more: false, next_offset: 0 },
  });
  vi.mocked(radioAPI.link).mockResolvedValue({
    code: 'OK',
    profile_id: 'company-1',
    activation_id: 'act-1',
    data: { total: 0, more: false, next_offset: 0 },
  });
});

afterEach(() => {
  vi.useRealTimers();
});

describe('EquipmentDetailPane Log tab placement', () => {
  it.each([
    [
      'concentrator',
      'CCR-CENTRO',
      [
        'Resumo',
        'PPP',
        'Interfaces',
        'IP',
        'Firewall',
        'Sistema',
        'Monitoramento',
        'Log',
        'Configuração',
        'Acesso',
      ],
    ],
    [
      RadioRoles.ap,
      'AP-NORTE',
      [
        'Resumo',
        'Clientes',
        'Rádio',
        'Interfaces',
        'IP',
        'Sistema',
        'Monitoramento',
        'Log',
        'Configuração',
        'Acesso',
      ],
    ],
    [
      RadioRoles.cpe,
      'CPE-0001',
      [
        'Resumo',
        'Enlace',
        'Cliente',
        'Roteador',
        'Log',
        'Configuração',
        'Acesso',
      ],
    ],
  ])(
    'shows Log right before Configuração and opens the Log tab for %s',
    async (role, name, expectedTabs) => {
      vi.mocked(deviceLogAPI.list).mockResolvedValue(okLogs(SAMPLE_ROWS));
      vi.mocked(deviceLogAPI.read).mockResolvedValue(okLogs([]));
      const device = makeDevice(role, `dev-${role}`, name);
      render(<EquipmentDetailPane {...makeDetailProps(device)} />);
      const tabs = within(
        screen.getByRole('tablist', { name: 'Ficha do equipamento' }),
      ).getAllByRole('tab');
      expect(tabs.map((t) => t.textContent)).toEqual(expectedTabs);
      fireEvent.click(screen.getByRole('tab', { name: 'Log' }));
      expect(await screen.findByText('Log do equipamento')).toBeVisible();
      expect(
        screen.getByRole('button', { name: /Sobre este bloco/ }),
      ).toHaveAttribute('title', DEVICE_LOG_FOOTER);
    },
  );
});

describe('DeviceLogTab rendering, filters and export', () => {
  it('renders category filters, compact columns, event links and the note in the header', async () => {
    vi.mocked(deviceLogAPI.list).mockResolvedValue(okLogs(SAMPLE_ROWS));
    render(
      <DeviceLogTab
        profile="company-1"
        activation="act-1"
        device={makeDevice('concentrator', 'dev-ccr', 'CCR-CENTRO')}
        connected
      />,
    );
    expect(await screen.findByText('Falha de login')).toBeVisible();
    const chipGroup = screen.getByRole('group', { name: 'Categorias do log' });
    const chips = within(chipGroup).getAllByRole('button');
    expect(chips.map((b) => b.textContent)).toEqual(
      LOG_CATEGORIES.map((c) => c.label),
    );
    expect(chips[0]).toHaveClass('on');
    expect(screen.getByRole('button', { name: 'Mostrar' })).toBeVisible();
    expect(
      screen.getByRole('combobox', { name: 'Período do log' }),
    ).toHaveValue('1h');
    expect(screen.getByText('Ao vivo')).toBeVisible();
    expect(screen.getByRole('button', { name: 'Exportar' })).toBeVisible();
    const table = within(screen.getByRole('table'));
    const headers = table.getAllByRole('columnheader');
    expect(headers.map((h) => h.textContent?.trim())).toEqual([
      'Quando',
      'Severidade',
      'Mensagem',
      'Evento',
    ]);
    expect(table.getByText('erro')).toHaveClass('st-off');
    expect(
      table.getByText('login failure for user erp from 192.0.2.250 via api'),
    ).toHaveClass('mono');
    const eventLink = table.getByRole('link', { name: 'Falha de login' });
    expect(eventLink).toHaveAttribute('href', '#eventos');
    expect(table.queryByText('546 vezes')).not.toBeInTheDocument();
    fireEvent.click(screen.getByRole('button', { name: 'Colunas' }));
    expect(
      screen.getByRole('checkbox', { name: 'Categoria' }),
    ).not.toBeChecked();
    fireEvent.click(screen.getByRole('checkbox', { name: 'Repetida' }));
    expect(table.getByText('546 vezes')).toBeVisible();
    expect(table.getAllByText('—').length).toBeGreaterThanOrEqual(2);
    expect(
      screen.getByRole('button', { name: /Sobre este bloco/ }),
    ).toHaveAttribute('title', DEVICE_LOG_FOOTER);
  });

  it('triggers deviceLogAPI.list on category and period changes, filters via Mostrar and exports', async () => {
    vi.mocked(deviceLogAPI.list).mockResolvedValue(okLogs(SAMPLE_ROWS));
    vi.mocked(deviceLogAPI.export).mockResolvedValue('OK');
    render(
      <DeviceLogTab
        profile="company-1"
        activation="act-1"
        device={makeDevice('concentrator', 'dev-ccr', 'CCR-CENTRO')}
        connected
      />,
    );
    await screen.findByText('Falha de login');
    expect(deviceLogAPI.list).toHaveBeenLastCalledWith('company-1', 'act-1', {
      device_id: 'dev-ccr',
      period: '1h',
      limit: 500,
    });
    fireEvent.click(screen.getByRole('button', { name: 'Acesso' }));
    await waitFor(() =>
      expect(deviceLogAPI.list).toHaveBeenLastCalledWith('company-1', 'act-1', {
        device_id: 'dev-ccr',
        category: 'access',
        period: '1h',
        limit: 500,
      }),
    );
    fireEvent.click(screen.getByRole('button', { name: 'Mostrar' }));
    fireEvent.click(
      within(screen.getByRole('menu', { name: 'Mostrar' })).getByRole(
        'checkbox',
        { name: /^Informativos$/i },
      ),
    );
    expect(
      screen.queryByText(/terminating\.\.\. - peer is not responding/),
    ).not.toBeInTheDocument();
    fireEvent.change(screen.getByRole('combobox', { name: 'Período do log' }), {
      target: { value: '30d' },
    });
    await waitFor(() =>
      expect(deviceLogAPI.list).toHaveBeenLastCalledWith('company-1', 'act-1', {
        device_id: 'dev-ccr',
        category: 'access',
        period: '30d',
        limit: 500,
      }),
    );
    fireEvent.click(screen.getByRole('button', { name: 'Exportar' }));
    await waitFor(() =>
      expect(deviceLogAPI.export).toHaveBeenCalledWith('company-1', 'act-1', {
        device_id: 'dev-ccr',
        category: 'access',
        period: '30d',
      }),
    );
    expect(await screen.findByText('Arquivo salvo.')).toBeVisible();
  });
});

describe('DeviceLogTab CPE contact notices', () => {
  it.each([
    [
      RadioCodes.SSH_NEGOTIATION_FAILED,
      'Criptografia do equipamento não negociada',
    ],
    [RadioCodes.REMOTE_AUTH_FAILED, 'Senha recusada pelo equipamento'],
    [
      RadioCodes.SSH_AUTH_METHOD_UNSUPPORTED,
      'O equipamento não aceita login por senha',
    ],
    ['TRUST_CHANGED', 'A chave SSH mudou'],
    ['', 'Confirme a primeira conexão'],
  ])(
    'shows the contact cause %s when the CPE has no stored pin',
    async (code, text) => {
      vi.mocked(deviceLogAPI.list).mockResolvedValue(okLogs([]));
      vi.mocked(deviceLogAPI.read).mockResolvedValue({
        code: 'TRUST_REQUIRED',
        profile_id: 'company-1',
        activation_id: 'act-1',
      });
      const device = { ...makeDevice(RadioRoles.cpe), fingerprint: '' };
      if (code) {
        device.last_attempt = {
          code,
          state: 'FAILED',
          at: '2026-11-19T14:02:11Z',
          job_id: 'contact',
        };
      }
      render(
        <DeviceLogTab
          profile="company-1"
          activation="act-1"
          device={device}
          connected
        />,
      );
      expect(await screen.findByText(new RegExp(text))).toBeVisible();
    },
  );
});

describe('DeviceLogTab auto-refresh and CPE on-demand read', () => {
  it('auto-refreshes every 10 s without flickering to loading state and stops on unmount', async () => {
    vi.useFakeTimers();
    let round = 0;
    vi.mocked(deviceLogAPI.list).mockImplementation(async () => {
      round += 1;
      return okLogs([
        makeLogRow({ message: `linha-atualizacao-${round}`, event: '' }),
      ]);
    });
    const view = render(
      <DeviceLogTab
        profile="company-1"
        activation="act-1"
        device={makeDevice('concentrator', 'dev-ccr', 'CCR-CENTRO')}
        connected
      />,
    );
    await act(async () => {});
    expect(screen.getByText('linha-atualizacao-1')).toBeVisible();
    expect(screen.queryByLabelText('Carregando')).not.toBeInTheDocument();
    expect(deviceLogAPI.read).not.toHaveBeenCalled();
    await act(async () => {
      await vi.advanceTimersByTimeAsync(10_000);
    });
    expect(screen.getByText('linha-atualizacao-2')).toBeVisible();
    expect(screen.queryByLabelText('Carregando')).not.toBeInTheDocument();
    view.unmount();
    const callsAfterUnmount = vi.mocked(deviceLogAPI.list).mock.calls.length;
    await act(async () => {
      await vi.advanceTimersByTimeAsync(20_000);
    });
    expect(deviceLogAPI.list).toHaveBeenCalledTimes(callsAfterUnmount);
  });

  it('reads CPE on open and every 60 s and keeps stored rows with kit notice when CPE is offline', async () => {
    vi.useFakeTimers();
    vi.mocked(deviceLogAPI.list).mockResolvedValue(
      okLogs([
        makeLogRow({
          category: 'wireless',
          message: 'linha salva antes da queda',
          event: '',
        }),
      ]),
    );
    vi.mocked(deviceLogAPI.read)
      .mockResolvedValueOnce({
        code: 'CONNECT_FAILED',
        profile_id: 'company-1',
        activation_id: 'act-1',
      })
      .mockResolvedValueOnce(okLogs([]));
    render(
      <DeviceLogTab
        profile="company-1"
        activation="act-1"
        device={makeDevice(RadioRoles.cpe, 'dev-cpe', 'CPE-0001')}
        connected
      />,
    );
    await act(async () => {});
    expect(deviceLogAPI.read).toHaveBeenCalledTimes(1);
    expect(deviceLogAPI.read).toHaveBeenCalledWith(
      'company-1',
      'act-1',
      'dev-cpe',
    );
    expect(screen.getByText('linha salva antes da queda')).toBeVisible();
    expect(
      screen.getByText(/Não foi possível ler o log da CPE agora/),
    ).toBeVisible();
    expect(screen.getByRole('button', { name: 'Exportar' })).toBeEnabled();
    await act(async () => {
      await vi.advanceTimersByTimeAsync(60_000);
    });
    expect(deviceLogAPI.read).toHaveBeenCalledTimes(2);
    expect(
      screen.queryByText(/Não foi possível ler o log da CPE agora/),
    ).not.toBeInTheDocument();
  });
});
