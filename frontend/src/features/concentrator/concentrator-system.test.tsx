import { act, render, screen } from '@testing-library/react';
import { expect, it, vi } from 'vitest';
import type { PPReadResult } from '../../platform/wails/presentation';
import { ConcentratorClock } from './concentrator-system';

function clock(difference: number): PPReadResult {
  const rows = [
    {
      kind: 'clock',
      uptime: { known: false, min: 0, max: 0 },
      concentrator: {
        fields: {
          date: '2026-11-25',
          time: '14:00:00',
          difference: String(difference),
        },
      },
    },
  ];
  return {
    scope: 'conc-clock',
    started_at: '2026-11-25T17:00:00Z',
    ended_at: '2026-11-25T17:00:00Z',
    duration_ns: 0,
    rows,
  };
}

it('warns at absolute clock offsets over 60 seconds', () => {
  const { rerender } = render(<ConcentratorClock result={clock(60)} />);
  expect(screen.getByText('60 s')).not.toHaveClass('st-aviso');
  rerender(<ConcentratorClock result={clock(-61)} />);
  expect(screen.getByText('-61 s')).toHaveClass('st-aviso');
});

it('advances the RouterOS wall clock across midnight and shows only the v6 NTP fields', async () => {
  const at = '2026-11-26T02:59:59Z';
  vi.useFakeTimers();
  vi.setSystemTime(new Date(at));
  try {
    const result = clock(0);
    const rows = [
      {
        ...result.rows[0],
        concentrator: {
          fields: {
            'sampled-at': at,
            'router-at': '2026-11-25T23:59:59-03:00',
          },
        },
      },
    ];
    render(
      <ConcentratorClock
        result={{ ...result, remote_version: '6.49.13', ended_at: at, rows }}
      />,
    );
    expect(screen.getByText('2026-11-25 23:59:59')).toBeVisible();
    await act(() => vi.advanceTimersByTimeAsync(1000));
    expect(screen.getByText('2026-11-26 00:00:00')).toBeVisible();
    expect(screen.getByText('Last Adjustment')).toBeVisible();
    expect(screen.queryByText('Synced Stratum')).not.toBeInTheDocument();
    expect(
      screen.getAllByTitle('Esta versão do RouterOS não informa').length,
    ).toBeGreaterThan(0);
  } finally {
    vi.useRealTimers();
  }
});
