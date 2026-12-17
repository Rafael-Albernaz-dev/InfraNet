import { act, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import {
  CollectorContext,
  localCollector,
} from '../access/collector/collector-context';
import { CollectorJourneyContext } from '../access/collector/collector-journey-context';
import {
  collectorAPI,
  type NetworkServiceStatus,
} from '../../platform/wails/collector';
import { NetworkServiceTab } from './network-service-tab';
import { UNIFIED_INVITE_ERROR } from './network-service-model';
import { CollectorHealthCard } from './collector-health-card';

const SERVER_STATUS = {
  ...localCollector,
  host: '192.0.2.10',
  selected: true,
  connected: true,
};

function renderNetworkTab(opts: {
  selected?: boolean;
  technician?: boolean;
  onMigrate?: () => void;
}) {
  return render(
    <CollectorJourneyContext.Provider
      value={{ open: () => opts.onMigrate?.() }}
    >
      <CollectorContext.Provider
        value={{
          status: opts.selected === false ? localCollector : SERVER_STATUS,
          account: opts.technician ? 'tecnico-02' : 'admin-01',
          technician: Boolean(opts.technician),
          update: () => {},
        }}
      >
        <NetworkServiceTab />
      </CollectorContext.Provider>
    </CollectorJourneyContext.Provider>,
  );
}

describe('NetworkServiceTab', () => {
  afterEach(() => {
    vi.restoreAllMocks();
    vi.useRealTimers();
  });

  it('links as admin, clears invite input, and waits for first sync without leaking invite', async () => {
    const linkedStatus: NetworkServiceStatus = {
      linked: true,
      account_name: 'Provedor-0001',
      endpoint: 'https://coletor.exemplo.com.br',
      linked_at: '2026-12-02T15:00:00Z',
      linked_by: 'admin-01',
      state: 'VINCULADO',
      queue_size: 0,
    };
    const statusSpy = vi
      .spyOn(collectorAPI, 'networkServiceStatus')
      .mockResolvedValue({
        code: 'OK',
        status: { linked: false, state: 'NAO_VINCULADO', queue_size: 0 },
      });
    const linkSpy = vi
      .spyOn(collectorAPI, 'networkServiceLink')
      .mockResolvedValue({ code: 'OK', status: linkedStatus });

    const view = renderNetworkTab({});
    await screen.findByText('Não vinculada');
    fireEvent.click(
      screen.getByRole('button', { name: 'Vincular ao Serviço de Rede' }),
    );
    fireEvent.change(screen.getByLabelText('Endereço do Serviço de Rede'), {
      target: { value: 'https://coletor.exemplo.com.br' },
    });
    const secretInvite = 'atlasci_pref_supersecret';
    fireEvent.change(screen.getByLabelText('Token'), {
      target: { value: secretInvite },
    });
    statusSpy.mockResolvedValue({ code: 'OK', status: linkedStatus });
    fireEvent.click(screen.getByRole('button', { name: 'Vincular' }));

    await screen.findByText('Vinculada · aguardando o primeiro envio');
    expect(screen.getByText('Nenhum envio concluído ainda')).toBeTruthy();
    expect(screen.getByText('Nenhuma chamada registrada ainda.')).toBeTruthy();
    expect(screen.queryByText('Enviando')).toBeNull();
    expect(linkSpy).toHaveBeenCalledWith(
      'https://coletor.exemplo.com.br',
      secretInvite,
    );
    expect(screen.getByText('Provedor-0001')).toBeTruthy();
    expect(screen.getByText('https://coletor.exemplo.com.br')).toBeTruthy();
    expect(view.container.textContent).not.toContain(secretInvite);
    expect(view.container.textContent).not.toMatch(/atlas/i);
  });

  it('shows unified error and keeps dialog open on rejected invite', async () => {
    vi.spyOn(collectorAPI, 'networkServiceStatus').mockResolvedValue({
      code: 'OK',
      status: { linked: false, state: 'NAO_VINCULADO', queue_size: 0 },
    });
    vi.spyOn(collectorAPI, 'networkServiceLink').mockResolvedValue({
      code: 'UNAUTHENTICATED',
    });

    renderNetworkTab({});
    await screen.findByText('Não vinculada');
    fireEvent.click(
      screen.getByRole('button', { name: 'Vincular ao Serviço de Rede' }),
    );
    fireEvent.change(screen.getByLabelText('Endereço do Serviço de Rede'), {
      target: { value: 'https://coletor.exemplo.com.br' },
    });
    const inviteInput = screen.getByLabelText('Token') as HTMLInputElement;
    fireEvent.change(inviteInput, { target: { value: 'atlasci_bad_token' } });
    fireEvent.click(screen.getByRole('button', { name: 'Vincular' }));

    expect(await screen.findByRole('alert')).toHaveTextContent(
      UNIFIED_INVITE_ERROR,
    );
    expect(screen.getByRole('dialog')).toBeTruthy();
    expect(inviteInput.value).toBe('');
  });

  it('rejects non-loopback http address before calling backend', async () => {
    vi.spyOn(collectorAPI, 'networkServiceStatus').mockResolvedValue({
      code: 'OK',
      status: { linked: false, state: 'NAO_VINCULADO', queue_size: 0 },
    });
    const linkSpy = vi.spyOn(collectorAPI, 'networkServiceLink');

    renderNetworkTab({});
    await screen.findByText('Não vinculada');
    fireEvent.click(
      screen.getByRole('button', { name: 'Vincular ao Serviço de Rede' }),
    );
    fireEvent.change(screen.getByLabelText('Endereço do Serviço de Rede'), {
      target: { value: 'http://192.0.2.50:8080' },
    });
    fireEvent.change(screen.getByLabelText('Token'), {
      target: { value: 'atlasci_a_b' },
    });
    fireEvent.click(screen.getByRole('button', { name: 'Vincular' }));

    expect(await screen.findByRole('alert')).toHaveTextContent('https://');
    expect(linkSpy).not.toHaveBeenCalled();
  });
});

describe('NetworkServiceTab roles, live cadence, and health row', () => {
  afterEach(() => {
    vi.restoreAllMocks();
    vi.useRealTimers();
  });

  it('shows read-only view for technician without Vincular button', async () => {
    vi.spyOn(collectorAPI, 'networkServiceStatus').mockResolvedValue({
      code: 'OK',
      status: { linked: false, state: 'NAO_VINCULADO', queue_size: 0 },
    });
    renderNetworkTab({ technician: true });
    expect(await screen.findByText('Só o Administrador vincula.')).toBeTruthy();
    expect(
      screen.queryByRole('button', { name: 'Vincular ao Serviço de Rede' }),
    ).toBeNull();
  });

  it('shows local PC unavailable card and never calls NetworkServiceStatus', () => {
    const statusSpy = vi.spyOn(collectorAPI, 'networkServiceStatus');
    const onMigrate = vi.fn();
    renderNetworkTab({ selected: false, onMigrate });
    expect(screen.getByText('Indisponível')).toBeTruthy();
    fireEvent.click(
      screen.getByRole('button', { name: 'Levar para um servidor' }),
    );
    expect(onMigrate).toHaveBeenCalledTimes(1);
    expect(statusSpy).not.toHaveBeenCalled();
  });

  it('renders revoked state with Vincular de novo and updates age every 1s', async () => {
    vi.useFakeTimers();
    const baseNow = Date.parse('2026-12-02T15:00:10Z');
    vi.setSystemTime(baseNow);
    const statusSpy = vi
      .spyOn(collectorAPI, 'networkServiceStatus')
      .mockResolvedValue({
        code: 'OK',
        status: {
          linked: true,
          account_name: 'Provedor-0001',
          endpoint: 'http://127.0.0.1:18080',
          state: 'OK',
          last_call_at: '2026-12-02T15:00:06Z',
          last_status_code: 200,
          queue_size: 0,
        },
      });
    renderNetworkTab({});
    await act(async () => {
      vi.advanceTimersByTime(0);
      await Promise.resolve();
    });
    expect(screen.getByText(/última chamada há 4 s/)).toBeTruthy();
    await act(async () => {
      vi.advanceTimersByTime(3000);
    });
    expect(screen.getByText(/última chamada há 7 s/)).toBeTruthy();
    await act(async () => {
      vi.advanceTimersByTime(7000);
      await Promise.resolve();
    });
    expect(statusSpy.mock.calls.length).toBeGreaterThanOrEqual(2);
  });

  it('shows Serviço de Rede row in CollectorHealthCard with single status read', () => {
    const statusSpy = vi.spyOn(collectorAPI, 'networkServiceStatus');
    render(
      <CollectorHealthCard
        selected
        initial={{
          measured_at: '2026-12-02T15:00:05Z',
          ping_24h: { expected: 100, found: 100, successes: 100, gaps: 0 },
          metric_24h: { expected: 100, found: 100, successes: 100, gaps: 0 },
          explained_gaps: 0,
          failing_count: 0,
          no_access_count: 0,
          offline_count: 0,
          queue_pending: 0,
          slowest_ms: 500,
          slowest_device: 'CCR-1',
          server: {
            cpu_percent: 10,
            memory_bytes: 100 * 1024 * 1024,
            db_bytes: 10 * 1000 * 1000,
            disk_free_bytes: 20 * 1000 * 1000 * 1000,
          },
          devices: [],
        }}
        initialNetworkService={{
          linked: true,
          state: 'FORA_DO_AR',
          last_status_code: 503,
          pending_events: 37,
          pending_session_changes: 12,
          queue_size: 49,
        }}
      />,
    );
    expect(screen.getByText('Serviço de Rede')).toBeTruthy();
    expect(screen.getByText('Fora do ar')).toBeTruthy();
    expect(screen.getByText(/49 itens aguardando/)).toBeTruthy();
    expect(statusSpy).not.toHaveBeenCalled();
  });
});

describe('NetworkServiceTab DEADLINE and collector unreachable states', () => {
  afterEach(() => {
    vi.restoreAllMocks();
    vi.useRealTimers();
  });

  it.each([
    ['OK', 200, /Enviando/],
    ['ATLAS_FORA', 0, /Serviço de Rede fora do ar/],
  ] as const)(
    'shows the first sync result %s within 2s',
    async (state, code, label) => {
      vi.useFakeTimers();
      const pending = { linked: true, state: 'VINCULADO', queue_size: 0 };
      const spy = vi
        .spyOn(collectorAPI, 'networkServiceStatus')
        .mockResolvedValue({ code: 'OK', status: pending });
      renderNetworkTab({});
      await act(async () => {
        await vi.advanceTimersByTimeAsync(0);
      });
      const waiting = 'Vinculada · aguardando o primeiro envio';
      expect(screen.getByText(waiting)).toBeTruthy();
      spy.mockResolvedValue({
        code: 'OK',
        status: {
          ...pending,
          state,
          last_status_code: code,
          last_call_at: new Date().toISOString(),
        },
      });
      await act(async () => {
        await vi.advanceTimersByTimeAsync(2_000);
      });
      expect(screen.queryByText(waiting)).toBeNull();
      expect(screen.getByText(label)).toBeTruthy();
    },
  );

  it('closes dialog and shows Vinculando… on DEADLINE until 10s poll resolves', async () => {
    vi.useFakeTimers();
    const statusSpy = vi
      .spyOn(collectorAPI, 'networkServiceStatus')
      .mockResolvedValue({
        code: 'OK',
        status: { linked: false, state: 'NAO_VINCULADO', queue_size: 0 },
      });
    vi.spyOn(collectorAPI, 'networkServiceLink').mockResolvedValue({
      code: 'DEADLINE_EXCEEDED',
    });

    renderNetworkTab({});
    await act(async () => {
      vi.advanceTimersByTime(0);
      await Promise.resolve();
    });
    fireEvent.click(
      screen.getByRole('button', { name: 'Vincular ao Serviço de Rede' }),
    );
    fireEvent.change(screen.getByLabelText('Endereço do Serviço de Rede'), {
      target: { value: 'https://coletor.exemplo.com.br' },
    });
    fireEvent.change(screen.getByLabelText('Token'), {
      target: { value: 'atlasci_slow_token' },
    });
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Vincular' }));
      await Promise.resolve();
    });

    expect(screen.queryByRole('dialog')).toBeNull();
    expect(screen.getByText('Vinculando…')).toBeTruthy();
    expect(
      screen.queryByRole('button', { name: 'Vincular ao Serviço de Rede' }),
    ).toBeNull();

    statusSpy.mockResolvedValue({
      code: 'OK',
      status: {
        linked: true,
        account_name: 'Provedor Lento',
        endpoint: 'https://coletor.exemplo.com.br',
        state: 'OK',
        last_call_at: '2026-12-02T15:00:05Z',
        last_status_code: 200,
        queue_size: 0,
      },
    });
    await act(async () => {
      vi.advanceTimersByTime(2_000);
      await Promise.resolve();
    });
    expect(screen.getByText('Enviando')).toBeTruthy();
  });
});

describe('NetworkServiceTab collector unreachable states', () => {
  afterEach(() => {
    vi.restoreAllMocks();
    vi.useRealTimers();
  });

  it('shows DataBlock error without Vincular when collector fails on first read', async () => {
    vi.useFakeTimers();
    const statusSpy = vi
      .spyOn(collectorAPI, 'networkServiceStatus')
      .mockResolvedValue({ code: 'SERVICE_UNAVAILABLE' });

    renderNetworkTab({});
    await act(async () => {
      vi.advanceTimersByTime(0);
      await Promise.resolve();
    });

    expect(
      screen.getByText(/Não foi possível falar com o coletor agora/),
    ).toBeTruthy();
    expect(screen.queryByText('Não vinculada')).toBeNull();
    expect(
      screen.queryByRole('button', { name: 'Vincular ao Serviço de Rede' }),
    ).toBeNull();
    await act(async () => {
      vi.advanceTimersByTime(2_000);
      await Promise.resolve();
    });
    expect(statusSpy.mock.calls.length).toBeGreaterThanOrEqual(2);
  });

  it('keeps stale status and counts Coletor sem resposta há N s every 1s', async () => {
    vi.useFakeTimers();
    const baseNow = Date.parse('2026-12-02T15:00:10Z');
    vi.setSystemTime(baseNow);
    const statusSpy = vi
      .spyOn(collectorAPI, 'networkServiceStatus')
      .mockResolvedValueOnce({
        code: 'OK',
        status: {
          linked: true,
          account_name: 'Provedor-0001',
          endpoint: 'http://127.0.0.1:18080',
          state: 'OK',
          last_call_at: '2026-12-02T15:00:06Z',
          last_status_code: 200,
          queue_size: 0,
        },
      })
      .mockResolvedValue({ code: 'SERVICE_UNAVAILABLE' });

    renderNetworkTab({});
    await act(async () => {
      vi.advanceTimersByTime(0);
      await Promise.resolve();
    });
    expect(screen.getByText('Enviando')).toBeTruthy();

    await act(async () => {
      vi.advanceTimersByTime(2_000);
      await Promise.resolve();
    });
    expect(screen.getByText('Enviando')).toBeTruthy();
    expect(screen.getByText('Coletor sem resposta há 0 s')).toBeTruthy();

    await act(async () => {
      vi.advanceTimersByTime(3_000);
    });
    expect(screen.getByText('Coletor sem resposta há 3 s')).toBeTruthy();
    expect(statusSpy).toHaveBeenCalledTimes(3);
  });
});
