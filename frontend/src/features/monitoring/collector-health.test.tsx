import { act, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import {
  collectorAPI,
  type CollectorReadHealth,
} from '../../platform/wails/collector';
import { RadioRoles } from '../equipment/radio-contract';
import { CollectorHealthCard } from './collector-health-card';
import { CollectorHealthPage } from './collector-health-page';
import {
  eventDetailText,
  eventDurationText,
  eventKindLabel,
} from './events-format';

function makeHealth(
  overrides?: Partial<CollectorReadHealth>,
): CollectorReadHealth {
  return {
    measured_at: '2026-12-01T12:00:00Z',
    ping_24h: { expected: 1000, found: 1000, successes: 1000, gaps: 0 },
    metric_24h: { expected: 1000, found: 985, successes: 985, gaps: 15 },
    explained_gaps: 13,
    failing_count: 1,
    no_access_count: 1,
    offline_count: 1,
    queue_pending: 0,
    slowest_ms: 8800,
    slowest_device: 'AP-NORTE',
    server: {
      cpu_percent: 18,
      memory_bytes: 149 * 1024 * 1024,
      db_bytes: 75 * 1000 * 1000,
      disk_free_bytes: 41 * 1000 * 1000 * 1000,
    },
    devices: [
      {
        device_id: 'dev-ccr',
        name: 'CCR-CENTRO',
        role: 'concentrator',
        status: 'ok',
        last_read_at: '2026-12-01T11:59:56Z',
        success_24h_pct: 100,
        has_success_24h: true,
        ping_only: false,
        gaps_24h: 0,
        has_gaps_24h: true,
        common_error: '',
        common_error_count: 0,
        common_error_window: '',
        slowest_ms: 1200,
      },
      {
        device_id: 'dev-ap',
        name: 'AP-NORTE',
        role: RadioRoles.ap,
        status: 'failing',
        last_read_at: '2026-12-01T11:57:00Z',
        success_24h_pct: 87.0,
        has_success_24h: true,
        ping_only: false,
        gaps_24h: 19,
        has_gaps_24h: true,
        common_error: 'timeout',
        common_error_count: 19,
        common_error_window: '12h',
        slowest_ms: 8800,
      },
      {
        device_id: 'dev-off',
        name: 'AP-SUL',
        role: RadioRoles.ap,
        status: 'offline',
        last_read_at: '2026-11-18T22:47:00Z',
        success_24h_pct: 0,
        has_success_24h: false,
        ping_only: false,
        gaps_24h: 0,
        has_gaps_24h: false,
        common_error: '',
        common_error_count: 0,
        common_error_window: '',
        slowest_ms: 0,
      },
      {
        device_id: 'dev-cpe',
        name: 'CPE-0004',
        role: RadioRoles.cpe,
        status: 'no_access',
        last_read_at: '2026-11-15T09:10:00Z',
        success_24h_pct: 0,
        has_success_24h: false,
        ping_only: false,
        gaps_24h: 0,
        has_gaps_24h: false,
        common_error: 'refused',
        common_error_count: 0,
        common_error_window: '',
        slowest_ms: 0,
      },
      {
        device_id: 'dev-ping',
        name: 'ENERGIA-NORTE',
        role: 'power',
        status: 'ping_only',
        last_read_at: '',
        success_24h_pct: 100,
        has_success_24h: true,
        ping_only: true,
        gaps_24h: 0,
        has_gaps_24h: true,
        common_error: '',
        common_error_count: 0,
        common_error_window: '',
        slowest_ms: 0,
      },
    ],
    ...overrides,
  };
}

describe('Saúde da coleta', () => {
  beforeEach(() => {
    vi.useFakeTimers();
  });

  afterEach(() => {
    vi.useRealTimers();
    vi.restoreAllMocks();
  });

  it('oculta o cartão quando o coletor está neste computador', () => {
    const spy = vi.spyOn(collectorAPI, 'health');
    const { container } = render(
      <CollectorHealthCard selected={false} onOpenDetails={vi.fn()} />,
    );
    expect(container.textContent).toBe('');
    expect(spy).not.toHaveBeenCalled();
  });

  it('atualiza números sozinho a cada 10 s sem botão Atualizar e para ao sair', async () => {
    const first = makeHealth({ queue_pending: 0 });
    const second = makeHealth({ queue_pending: 3 });
    const spy = vi
      .spyOn(collectorAPI, 'health')
      .mockResolvedValueOnce({ code: 'OK', health: first })
      .mockResolvedValueOnce({ code: 'OK', health: second });

    const { unmount } = render(
      <CollectorHealthCard selected onOpenDetails={vi.fn()} />,
    );
    await act(async () => {
      await Promise.resolve();
      await Promise.resolve();
    });
    expect(
      screen.getByText('Fila de leitura').nextElementSibling,
    ).toHaveTextContent('0');
    expect(screen.queryByRole('button', { name: 'Atualizar' })).toBeNull();

    await act(async () => {
      await vi.advanceTimersByTimeAsync(10_000);
    });
    expect(
      screen.getByText('Fila de leitura').nextElementSibling,
    ).toHaveTextContent('3');
    expect(spy).toHaveBeenCalledTimes(2);

    unmount();
    await act(async () => {
      await vi.advanceTimersByTimeAsync(20_000);
    });
    expect(spy).toHaveBeenCalledTimes(2);
  });

  it('filtra pelo Mostrar e navega ao clicar em Falha repetida e Sem acesso', () => {
    localStorage.clear();
    const openEquipment = vi.fn();
    const openDeviceEvents = vi.fn();
    render(
      <CollectorHealthPage
        onBack={vi.fn()}
        openEquipment={openEquipment}
        openDeviceEvents={openDeviceEvents}
        initial={makeHealth()}
      />,
    );

    expect(screen.getByText('CCR-CENTRO')).toBeInTheDocument();
    expect(screen.getByText('ENERGIA-NORTE')).toBeInTheDocument();
    expect(screen.getByText('100 %')).toBeInTheDocument();
    expect(screen.getByText('87,0 %')).toBeInTheDocument();
    expect(
      screen.getByText('Atualiza sozinha a cada 10 s'),
    ).toBeInTheDocument();

    fireEvent.click(screen.getByRole('button', { name: 'Mostrar' }));
    fireEvent.click(screen.getByLabelText(/Em dia/i));
    fireEvent.click(screen.getByLabelText(/Só ping/i));
    expect(screen.queryByText('CCR-CENTRO')).toBeNull();
    expect(screen.queryByText('ENERGIA-NORTE')).toBeNull();
    expect(screen.getByText('AP-NORTE')).toBeInTheDocument();
    expect(screen.getByText('AP-SUL')).toBeInTheDocument();
    expect(screen.getByText('CPE-0004')).toBeInTheDocument();

    fireEvent.click(screen.getByRole('button', { name: 'Falha repetida' }));
    expect(openDeviceEvents).toHaveBeenCalledWith('dev-ap');

    fireEvent.click(screen.getByRole('button', { name: 'Sem acesso' }));
    expect(openEquipment).toHaveBeenCalledWith('dev-cpe');
  });

  it('formata o evento READ_FAILING em curso e fechado', () => {
    expect(eventKindLabel('READ_FAILING')).toBe('Leitura falhando');
    const openRow = {
      device_id: 'dev-ap',
      device: 'AP-NORTE',
      subject: '',
      kind: 'READ_FAILING',
      started_at: '2026-12-01T10:00:00Z',
      ended_at: '',
      before: '12h',
      after: 'timeout',
      reason: '',
      source: 'collector',
      collector: 'local',
      count: 19,
    };
    expect(eventDetailText(openRow)).toContain('19 tempos esgotados em 12 h');
    expect(eventDurationText(openRow)).toBe('em curso');
  });
});

describe('Saúde da coleta · compartilhamento e visibilidade', () => {
  beforeEach(() => {
    vi.useFakeTimers();
  });

  afterEach(() => {
    vi.useRealTimers();
    vi.restoreAllMocks();
  });

  it('compartilha uma consulta em trânsito, não sobrepõe lenta e pausa com janela oculta', async () => {
    let resolveFirst!: (val: {
      code: string;
      health: CollectorReadHealth;
    }) => void;
    const firstPromise = new Promise<{
      code: string;
      health: CollectorReadHealth;
    }>((res) => {
      resolveFirst = res;
    });
    const spy = vi
      .spyOn(collectorAPI, 'health')
      .mockReturnValueOnce(firstPromise)
      .mockResolvedValue({
        code: 'OK',
        health: makeHealth({ queue_pending: 4 }),
      });

    const { container } = render(
      <>
        <CollectorHealthCard selected onOpenDetails={vi.fn()} />
        <CollectorHealthPage
          onBack={vi.fn()}
          openEquipment={vi.fn()}
          openDeviceEvents={vi.fn()}
        />
      </>,
    );

    await act(async () => {
      await Promise.resolve();
      await Promise.resolve();
    });

    // Card and page mounted together must share a single in-flight request.
    expect(spy).toHaveBeenCalledTimes(1);

    // Advancing past 10 s while the first request is still pending must not overlap.
    await act(async () => {
      await vi.advanceTimersByTimeAsync(15_000);
    });
    expect(spy).toHaveBeenCalledTimes(1);

    await act(async () => {
      resolveFirst({ code: 'OK', health: makeHealth({ queue_pending: 1 }) });
      await Promise.resolve();
      await Promise.resolve();
    });

    // Hidden window must pause polling; returning to visible queries immediately.
    const doc = container.ownerDocument;
    const visDesc = Object.getOwnPropertyDescriptor(
      Object.getPrototypeOf(doc),
      'visibilityState',
    );
    Object.defineProperty(doc, 'visibilityState', {
      configurable: true,
      get: () => 'hidden',
    });
    try {
      const countBeforeHidden = spy.mock.calls.length;
      await act(async () => {
        await vi.advanceTimersByTimeAsync(30_000);
      });
      expect(spy).toHaveBeenCalledTimes(countBeforeHidden);

      Object.defineProperty(doc, 'visibilityState', {
        configurable: true,
        get: () => 'visible',
      });
      await act(async () => {
        doc.dispatchEvent(new Event('visibilitychange'));
        await Promise.resolve();
        await Promise.resolve();
      });
      expect(spy).toHaveBeenCalledTimes(countBeforeHidden + 1);
    } finally {
      if (visDesc) {
        Object.defineProperty(doc, 'visibilityState', visDesc);
      } else {
        delete (doc as unknown as Record<string, unknown>).visibilityState;
      }
    }
  });
});

it('separates missing probes from unanswered pings and explains the columns', () => {
  const initial = makeHealth({
    gap_reasons: { no_samples: 3, offline: 7, read_failing: 3, unknown: 2 },
    ping_24h: { expected: 100, found: 80, successes: 60, gaps: 20 },
  });
  render(
    <>
      <CollectorHealthCard selected initial={initial} />
      <CollectorHealthPage
        initial={initial}
        openEquipment={vi.fn()}
        openDeviceEvents={vi.fn()}
      />
    </>,
  );
  expect(screen.getByText('75,0 %')).toBeVisible();
  expect(screen.getByText(/20 sem resposta/)).toBeVisible();
  expect(
    screen.getByText('Motivos das lacunas (15)').closest('details'),
  ).not.toHaveAttribute('open');
  expect(screen.getByText('Com problema agora').nextElementSibling).toHaveClass(
    'st-off',
  );
  expect(
    screen.getByText('Ping 24 h').parentElement?.parentElement?.children,
  ).toHaveLength(6);
  fireEvent.click(screen.getByText(/Motivos das lacunas/));
  expect(
    screen.getByText('Equipamento sem resposta').nextElementSibling,
  ).toHaveTextContent('7');
  expect(
    screen.getByText('Leitura falhando').nextElementSibling,
  ).toHaveTextContent('3');
  expect(screen.getByText('Lacunas 24 h').closest('th')).toHaveAttribute(
    'title',
    expect.stringContaining('sem amostra'),
  );
});

it('starts health at 25 devices per page', () => {
  localStorage.clear();
  const initial = makeHealth();
  initial.devices = Array.from({ length: 26 }, (_, i) => ({
    ...initial.devices[0],
    device_id: String(i),
    name: 'Device ' + i,
  }));
  render(
    <CollectorHealthPage
      initial={initial}
      openEquipment={vi.fn()}
      openDeviceEvents={vi.fn()}
    />,
  );
  expect(screen.getAllByRole('row')).toHaveLength(26);
  fireEvent.click(screen.getByRole('button', { name: 'Próxima' }));
  expect(screen.getAllByRole('row')).toHaveLength(2);
});

it('uses warning only on the current problem count and distinguishes linked from rejected service', () => {
  const initial = makeHealth({ offline_count: 0 });
  const card = (state: string) => (
    <CollectorHealthCard
      selected
      initial={initial}
      initialNetworkService={{
        linked: true,
        state,
        queue_size: 0,
        last_call_at: initial.measured_at,
      }}
    />
  );
  const view = render(card('OK'));
  const count = screen.getByText('Com problema agora').nextElementSibling;
  expect(count).toHaveTextContent('2');
  expect(count).toHaveClass('st-aviso');
  expect(screen.getByText('Em dia')).toHaveClass('st-on');
  expect(screen.getByText('1 sem acesso')).not.toHaveClass('st-aviso');
  view.rerender(card('ERRO_CONTRATO'));
  expect(screen.getByText('Formato recusado')).toHaveClass('st-off');
});
