import { act, render, screen } from '@testing-library/react';
import { afterEach, expect, it, vi } from 'vitest';
import { PPPoEReadPanel } from '../../features/pppoe/pppoe-diagnostics';
import { ReadPanelBody } from '../../features/pppoe/pppoe-read-panel-body';
import { usePPReadState } from '../../features/pppoe/pppoe-read-state';
import { pppoeReadAPI } from '../../platform/wails/presentation';
import type { Device } from '../../features/equipment/equipment-api';
import type { ChartProps } from '../../shared/ui/Chart';

vi.mock('../../platform/wails/presentation', async () =>
  (await import('../../shared/testing/presentation-mock')).presentationMock({}),
);
vi.mock('../../shared/ui/Chart', () => ({
  Chart: (p: ChartProps) => (
    <output aria-label="pontos">
      {JSON.stringify({ x: p.x, values: p.series[0].values })}
    </output>
  ),
}));
const device = {
  id: 'router',
  name: 'Sintético',
  revision: 1,
  active: true,
} as Device;
const result = (data: object = {}) => ({
  code: 'OK',
  profile_id: 'company',
  activation_id: 'active',
  data: { total: 0, ...data },
});
function reading(started: string, ended: string, value: number) {
  return {
    scope: 'traffic',
    started_at: started,
    ended_at: ended,
    duration_ns: 2e9,
    rows: [
      {
        kind: 'session',
        row_id: 'row',
        login: 'synthetic',
        uptime: { known: true, min: 1, max: 1 },
        traffic: {
          points: [{ t: 1000, d: value, u: 10 }],
          download_bytes: '0',
          upload_bytes: '0',
          covered_ns: 1e9,
          gaps: 0,
        },
      },
    ],
  };
}
function OpenTraffic({ observation }: { observation: string }) {
  const props = {
    profile: 'company',
    activation: 'active',
    device,
    observation,
    rows: ['row'],
    traffic: true,
    panel: true,
  };
  const { setRoot, ...state } = usePPReadState(props);
  return (
    <section ref={setRoot}>
      <ReadPanelBody s={state} props={props} />
    </section>
  );
}
afterEach(() => {
  vi.useRealTimers();
  vi.resetAllMocks();
});
it('renews successful windows without erasing points and marks their interval as a gap', async () => {
  vi.useFakeTimers();
  vi.setSystemTime(new Date('2026-11-06T10:00:00Z'));
  vi.mocked(pppoeReadAPI.start).mockImplementation(async () =>
    result({
      job: {
        id: `job-${vi.mocked(pppoeReadAPI.start).mock.calls.length}`,
        state: 'RUNNING',
        code: 'OK',
      },
    }),
  );
  vi.mocked(pppoeReadAPI.status).mockImplementation(async (_p, _a, id) =>
    result({
      job: { id, state: id === 'job-1' ? 'SUCCEEDED' : 'RUNNING', code: 'OK' },
      read:
        id === 'job-1'
          ? reading('2026-11-06T10:00:00Z', '2026-11-06T10:00:02Z', 100)
          : reading('2026-11-06T10:00:55Z', '2026-11-06T10:00:57Z', 200),
    }),
  );
  vi.mocked(pppoeReadAPI.cancel).mockResolvedValue(result());
  const view = render(
    <PPPoEReadPanel
      profile="company"
      activation="active"
      device={device}
      observation="saved"
      rows={['row']}
      traffic
      panel
    />,
  );
  try {
    await act(async () => {
      await vi.advanceTimersByTimeAsync(1);
    });
    expect(pppoeReadAPI.start).toHaveBeenCalledTimes(1);
    expect(
      JSON.parse(screen.getByLabelText('pontos').textContent || '{}').values,
    ).toEqual([100]);
    await act(async () => {
      await vi.advanceTimersByTimeAsync(54000);
    });
    expect(pppoeReadAPI.start).toHaveBeenCalledTimes(1);
    await act(async () => {
      await vi.advanceTimersByTimeAsync(1001);
    });
    expect(pppoeReadAPI.start).toHaveBeenCalledTimes(2);
    const graph = JSON.parse(
      screen.getByLabelText('pontos').textContent || '{}',
    );
    expect(graph.values).toEqual([100, null, 200]);
    expect(graph.x[0]).toBeLessThan(graph.x[1]);
    expect(graph.x[1]).toBeLessThan(graph.x[2]);
  } finally {
    view.unmount();
  }
});

it('stops after the three bounded BUSY retries', async () => {
  vi.useFakeTimers();
  vi.mocked(pppoeReadAPI.start).mockResolvedValue({
    ...result(),
    code: 'BUSY',
  });
  const view = render(
    <PPPoEReadPanel
      profile="company"
      activation="active"
      device={device}
      observation="saved"
      rows={['row']}
      traffic
      panel
    />,
  );
  try {
    await act(async () => {
      await vi.advanceTimersByTimeAsync(120000);
    });
    expect(pppoeReadAPI.start).toHaveBeenCalledTimes(4);
    expect(screen.getByRole('alert')).toBeVisible();
    expect(screen.getByRole('button', { name: 'Ver ao vivo' })).toBeEnabled();
  } finally {
    view.unmount();
  }
});

it('resumes the open graph on a fresh observation after a renewal loses its target', async () => {
  vi.useFakeTimers();
  vi.setSystemTime(new Date('2026-11-06T10:00:00Z'));
  const start = vi.mocked(pppoeReadAPI.start);
  start
    .mockResolvedValueOnce(
      result({ job: { id: 'first', state: 'RUNNING', code: 'OK' } }),
    )
    .mockResolvedValueOnce({ ...result(), code: 'OBSERVATION_UNAVAILABLE' })
    .mockResolvedValue(
      result({ job: { id: 'resumed', state: 'RUNNING', code: 'OK' } }),
    );
  vi.mocked(pppoeReadAPI.status).mockImplementation(async (_p, _a, id) =>
    result({
      job: { id, state: id === 'first' ? 'SUCCEEDED' : 'RUNNING', code: 'OK' },
      read:
        id === 'first'
          ? reading('2026-11-06T10:00:00Z', '2026-11-06T10:00:02Z', 100)
          : reading('2026-11-06T10:01:10Z', '2026-11-06T10:01:12Z', 200),
    }),
  );
  vi.mocked(pppoeReadAPI.cancel).mockResolvedValue(result());
  const values = () =>
    JSON.parse(screen.getByLabelText('pontos').textContent || '{}').values;
  const view = render(<OpenTraffic observation="old" />);
  try {
    await act(async () => vi.advanceTimersByTimeAsync(1));
    await act(async () => vi.advanceTimersByTimeAsync(70000));
    expect(start.mock.calls.map((call) => call[5])).toEqual(['old', 'old']);
    expect(values()).toEqual([100]);
    view.rerender(<OpenTraffic observation="new" />);
    await act(async () => vi.advanceTimersByTimeAsync(1));
    expect(start.mock.calls.map((call) => call[5])).toEqual([
      'old',
      'old',
      'new',
    ]);
    expect(values()).toEqual([100, null, 200]);
  } finally {
    view.unmount();
  }
});

it('stopping between windows prevents renewal and preserves the graph', async () => {
  vi.useFakeTimers();
  vi.mocked(pppoeReadAPI.start).mockResolvedValue(
    result({ job: { id: 'job', state: 'RUNNING', code: 'OK' } }),
  );
  vi.mocked(pppoeReadAPI.status).mockResolvedValue(
    result({
      job: { id: 'job', state: 'SUCCEEDED', code: 'OK' },
      read: reading('2026-11-06T10:00:00Z', '2026-11-06T10:00:02Z', 100),
    }),
  );
  vi.mocked(pppoeReadAPI.cancel).mockResolvedValue(result());
  const view = render(
    <PPPoEReadPanel
      profile="company"
      activation="active"
      device={device}
      observation="saved"
      rows={['row']}
      traffic
      panel
    />,
  );
  try {
    await act(async () => {
      await vi.advanceTimersByTimeAsync(1);
    });
    screen.getByRole('button', { name: 'Parar' }).click();
    await act(async () => {
      await vi.advanceTimersByTimeAsync(120000);
    });
    expect(pppoeReadAPI.start).toHaveBeenCalledTimes(1);
    expect(
      JSON.parse(screen.getByLabelText('pontos').textContent || '{}').values,
    ).toEqual([100]);
    expect(screen.getByRole('button', { name: 'Ver ao vivo' })).toBeEnabled();
  } finally {
    view.unmount();
  }
});

it('cancels failed traffic windows before bounded transport retries', async () => {
  vi.useFakeTimers();
  vi.mocked(pppoeReadAPI.start).mockResolvedValue(
    result({ job: { id: 'lost', state: 'RUNNING', code: 'OK' } }),
  );
  vi.mocked(pppoeReadAPI.status).mockRejectedValue(
    new Error('synthetic status failure'),
  );
  vi.mocked(pppoeReadAPI.cancel).mockResolvedValue(result());
  const view = render(
    <PPPoEReadPanel
      profile="company"
      activation="active"
      device={device}
      observation="saved"
      rows={['row']}
      traffic
      panel
    />,
  );
  try {
    await act(async () => {
      await vi.advanceTimersByTimeAsync(1);
    });
    for (const delay of [5000, 15000, 30000]) {
      await act(async () => {
        await vi.advanceTimersByTimeAsync(delay);
      });
    }
    await act(async () => {
      await vi.advanceTimersByTimeAsync(120000);
    });
    expect(pppoeReadAPI.cancel).toHaveBeenCalledWith(
      'company',
      'active',
      'lost',
    );
    expect(pppoeReadAPI.start).toHaveBeenCalledTimes(4);
    expect(screen.getByRole('alert')).toBeVisible();
  } finally {
    view.unmount();
  }
});
