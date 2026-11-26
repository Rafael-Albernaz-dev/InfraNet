import { act, render, screen } from '@testing-library/react';
import { beforeEach, expect, it, vi } from 'vitest';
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

it.each(['concentrator', 'other'])(
  'refreshes Resources every two seconds on the %s Summary and cancels on exit',
  async (role) => {
    vi.useFakeTimers();
    vi.setSystemTime(new Date(at));
    try {
      const { unmount } = render(<SummaryTab p={props(role)} />);
      await act(() => vi.advanceTimersByTimeAsync(1));
      expect(api.start.mock.calls.map((args) => args[4])).toEqual([
        'conc-summary',
      ]);
      expect(screen.getByText('12 %')).toBeVisible();
      expect(screen.getByText('0.75 ms / 0 %')).toBeVisible();
      await act(() => vi.advanceTimersByTimeAsync(1000));
      expect(screen.getByText(/há 1 s/)).toBeVisible();
      expect(api.start).toHaveBeenCalledTimes(1);
      await act(() => vi.advanceTimersByTimeAsync(1000));
      expect(api.start).toHaveBeenCalledTimes(2);
      unmount();
      await act(() => vi.advanceTimersByTimeAsync(4000));
      expect(api.start).toHaveBeenCalledTimes(2);
      expect(api.cancelOperation).toHaveBeenCalledTimes(2);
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
