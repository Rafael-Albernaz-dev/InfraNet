import { render, screen } from '@testing-library/react';
import { it, expect, vi, afterEach } from 'vitest';
import { columns, inventorySortValue } from './inventory-columns';
import type { Device } from '../equipment/equipment-api';
import { formatDate } from '../equipment/network-format';

afterEach(() => vi.useRealTimers());
it('advances a ten-minute-old uptime each second, with the timestamp only in the tooltip', () => {
  const at = '2026-10-12T15:00:00Z';
  const device = { id: 'test', live: { at, uptime_seconds: 3600 } } as Device;
  const cell = columns.find((c) => c.id === 'uptime')!;
  vi.useFakeTimers();
  vi.setSystemTime(Date.parse(at) + 600000);
  const ctx = { device, now: Date.now(), credentials: [] };
  const view = render(<>{cell.cell(ctx)}</>);
  expect(screen.getByText('1 h 10 min 0 s').title).toContain(formatDate(at));
  expect(inventorySortValue('uptime', ctx)).toBe(4200);
  vi.advanceTimersByTime(1000);
  view.rerender(<>{cell.cell({ ...ctx, now: Date.now() })}</>);
  expect(screen.getByText('1 h 10 min 1 s')).toBeVisible();
});
