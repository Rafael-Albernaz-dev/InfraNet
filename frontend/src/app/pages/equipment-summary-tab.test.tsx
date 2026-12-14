import { act, render, screen } from '@testing-library/react';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import {
  RadioRoles,
  RadioTransports,
} from '../../features/equipment/radio-contract';
import { pppoeReadAPI } from '../../platform/wails/presentation';
import { device } from '../../shared/testing/equipment-test-fixture';
import { resetEquipmentMocks } from '../../shared/testing/equipment-setup';
import type { Props } from './equipment-detail';
import { SummaryTab } from './equipment-summary-tab';

vi.mock('../../platform/wails/presentation', async () =>
  (await import('../../shared/testing/presentation-mock')).presentationMock({}),
);

const scope = { code: 'OK', profile_id: 'profile', activation_id: 'active' };
const job = { id: 'job', code: 'OK', state: 'SUCCEEDED' };
const at = '2026-11-25T18:00:00Z';
const uptime = { known: false, min: 0, max: 0 };
const api = vi.mocked(pppoeReadAPI);
const starts = (scope: string) =>
  api.start.mock.calls.filter((args) => args[4] === scope);
function props(role: string): Props {
  return {
    profile: 'profile',
    activation: 'active',
    connected: true,
    ready: true,
    vault: true,
    locked: false,
    devices: [],
    credentials: [],
    selected: {
      ...device,
      role,
      fingerprint: 'pinned',
      result: {
        family: 'v7',
        version: '7.14.3',
        cpu_percent: 7,
        free_memory_bytes: 10,
        total_memory_bytes: 20,
        observed_at: at,
        interfaces: [],
        source: RadioTransports.ssh,
        identity: 'Router X',
        board: 'RB4011',
        uptime: '4d',
        quality: 'complete',
      },
    },
  } as unknown as Props;
}

beforeEach(() => {
  resetEquipmentMocks();
  api.start.mockResolvedValue({ ...scope, data: { job, total: 0 } });
  api.cancelOperation.mockResolvedValue(scope);
  const row = {
    kind: 'summary',
    uptime,
    concentrator: {
      fields: {
        cpu: '12',
        'free-memory': '1048576',
        'total-memory': '4194304',
        latency: '0.75',
        loss: '0',
      },
    },
  };
  api.status.mockResolvedValue({
    ...scope,
    data: {
      job,
      total: 1,
      read: {
        scope: 'conc-summary',
        started_at: at,
        ended_at: at,
        duration_ns: 0,
        rows: [row],
      },
    },
  });
});

afterEach(() => {
  vi.useRealTimers();
});

it.each(['concentrator', 'other'])(
  'refreshes Resources every two seconds on the %s Summary and cancels on exit',
  async (role) => {
    vi.useFakeTimers();
    vi.setSystemTime(new Date(at));
    try {
      const { unmount } = render(<SummaryTab p={props(role)} />);
      await act(() => vi.advanceTimersByTimeAsync(1));
      expect(starts('conc-summary')).toHaveLength(1);
      expect(starts('conc-pools')).toHaveLength(
        role === 'concentrator' ? 1 : 0,
      );
      expect(screen.getByText('12 %')).toBeVisible();
      expect(screen.getByText('0.75 ms / 0 %')).toBeVisible();
      await act(() => vi.advanceTimersByTimeAsync(1000));
      expect(screen.getByText(/há 1 s/)).toBeVisible();
      expect(starts('conc-summary')).toHaveLength(1);
      await act(() => vi.advanceTimersByTimeAsync(1000));
      expect(starts('conc-summary')).toHaveLength(2);
      const total = api.start.mock.calls.length;
      unmount();
      await act(() => vi.advanceTimersByTimeAsync(4000));
      expect(api.start).toHaveBeenCalledTimes(total);
      expect(api.cancelOperation).toHaveBeenCalledTimes(total);
    } finally {
      vi.useRealTimers();
    }
  },
);

it.each(Object.values(RadioRoles))(
  'does not start the Resources job on a RouterOS %s',
  async (role) => {
    vi.useFakeTimers();
    try {
      render(<SummaryTab p={props(role)} />);
      await act(() => vi.advanceTimersByTimeAsync(5000));
      expect(api.start).not.toHaveBeenCalled();
    } finally {
      vi.useRealTimers();
    }
  },
);

const collecting = {
  id: 'query',
  device_id: device.id,
  kind: 'device.query-start',
  state: 'RUNNING',
  code: 'OK',
};

it('keeps Resources updating while another equipment is being read', async () => {
  vi.useFakeTimers();
  render(
    <SummaryTab
      p={{
        ...props('concentrator'),
        job: { ...collecting, device_id: 'other' },
        busy: true,
        locked: true,
      }}
    />,
  );
  await act(() => vi.advanceTimersByTimeAsync(1));
  expect(screen.getByText('12 %')).toBeVisible();
  expect(starts('conc-summary')[0]?.[2]).toBe(device.id);
  await act(() => vi.advanceTimersByTimeAsync(2000));
  expect(starts('conc-summary')).toHaveLength(2);
});

it.each([
  [{ connected: false }, 'Sem conexão com o serviço.'],
  [{ vault: false }, 'Cofre bloqueado.'],
  [{ ready: false, vault: false }, 'Carregando dados do equipamento.'],
  [{ job: collecting }, 'Coleta em andamento neste equipamento.'],
  [{ busy: true, locked: true }, 'Operação em andamento.'],
  [{ locked: true, busy: false }, 'Operação em andamento.'],
] as const)(
  'shows the specific cause in the Resources block for %j',
  async (overrides, reason) => {
    render(<SummaryTab p={{ ...props('concentrator'), ...overrides }} />);
    await act(async () => {});
    expect(screen.getByText(reason)).toBeVisible();
    expect(api.start).not.toHaveBeenCalled();
  },
);

it('replaces Resources with the connection cause and resumes without reopening', async () => {
  vi.useFakeTimers();
  const equipment = props('concentrator');
  const view = render(<SummaryTab p={equipment} />);
  await act(() => vi.advanceTimersByTimeAsync(1));
  expect(screen.getByText('12 %')).toBeVisible();

  view.rerender(<SummaryTab p={{ ...equipment, connected: false }} />);
  expect(screen.queryByText('12 %')).not.toBeInTheDocument();
  expect(screen.getByText('Sem conexão com o serviço.')).toBeVisible();
  await act(() => vi.advanceTimersByTimeAsync(10000));
  expect(starts('conc-summary')).toHaveLength(1);
  expect(starts('conc-pools')).toHaveLength(1);

  view.rerender(<SummaryTab p={equipment} />);
  await act(() => vi.advanceTimersByTimeAsync(1));
  expect(screen.getByText('12 %')).toBeVisible();
  expect(starts('conc-summary')).toHaveLength(2);
  expect(starts('conc-pools')).toHaveLength(2);
});
