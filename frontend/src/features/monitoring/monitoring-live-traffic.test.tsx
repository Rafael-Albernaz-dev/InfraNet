import { render, screen } from '@testing-library/react';
import { expect, it, vi } from 'vitest';
import { monitoringSeriesAPI } from '../../platform/wails/monitoring';
import { pppoeReadAPI } from '../../platform/wails/pppoe';
import { MonitoringSeriesCard } from './monitoring-series-card';

vi.mock('../../shared/ui/Chart', () => ({
  Chart: ({ label }: { label: string }) => <div>{label}</div>,
}));

it('shows the live rate for the AP interface resolved from the selected window', async () => {
  const series = vi.spyOn(monitoringSeriesAPI, 'series').mockResolvedValue({
    code: 'OK',
    profile_id: 'p1',
    activation_id: 'a1',
    data: {
      device_id: 'd1',
      kind: 'ap_traffic',
      window: '10m',
      step_sec: 10,
      interface: 'wlan-b',
      points: [{ at: 1700000000, avg: 55, samples: 1 }],
      stats: { now: 55, gaps: 0 },
      markers: [],
      supported: true,
    },
  });

  vi.spyOn(pppoeReadAPI, 'start').mockResolvedValue({
    code: 'OK',
    profile_id: 'p1',
    activation_id: 'a1',
    data: {
      total: 2,
      read: {
        scope: 'health',
        started_at: '',
        ended_at: '',
        duration_ns: 0,
        rows: [
          { kind: 'uplink', name: 'wlan-a', download: { max: 3_000_000 } },
          { kind: 'uplink', name: 'wlan-b', download: { max: 67_000_000 } },
        ],
      },
    },
  } as unknown as Awaited<ReturnType<typeof pppoeReadAPI.start>>);

  render(
    <MonitoringSeriesCard
      profile="p1"
      activation="a1"
      deviceId="d1"
      kind="ap_traffic"
      title="Tráfego da wlan-a"
      defaultWindow="10m"
    />,
  );

  expect(await screen.findByText('67 Mbps')).toBeTruthy();
  expect(screen.getAllByText('Tráfego da wlan-b').length).toBeGreaterThan(0);
  expect(series).toHaveBeenCalledWith('p1', 'a1', {
    device_id: 'd1',
    kind: 'ap_traffic',
    window: '10m',
    interface: undefined,
  });
});
