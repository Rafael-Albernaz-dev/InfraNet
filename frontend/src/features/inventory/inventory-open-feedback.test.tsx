import { act, fireEvent, render, screen } from '@testing-library/react';
import { expect, it, vi } from 'vitest';
import { InventoryTable } from './inventory-table';
import type { InventoryState } from './inventory-selection-state';
import type { Device } from '../equipment/equipment-api';

it('shows Abrindo on the clicked equipment row and clears when returning from detail', () => {
  const openDevice = vi.fn();
  const device = {
    id: 'dev-1',
    name: 'RB4011-TQ',
    address: '192.0.2.7',
    role: 'concentrator',
    active: true,
    revision: 1,
  } as Device;
  const baseState = {
    devices: [device],
    credentials: [],
    groups: [],
    models: [],
    total: 1,
    ready: true,
    listError: '',
    detailOpen: false,
    displayNow: new Date('2026-11-17T16:00:00Z'),
    selectedRows: {},
    setSelectedRows: vi.fn(),
    openDevice,
  } as unknown as InventoryState;

  const view = render(<InventoryTable p={baseState} />);
  const row = screen.getByText('RB4011-TQ').closest('tr')!;
  fireEvent.click(row);
  expect(openDevice).not.toHaveBeenCalled();
  fireEvent.doubleClick(row);
  expect(openDevice).toHaveBeenCalledWith(device);
  expect(row).toHaveClass('opening');
  expect(screen.getByText(/Abrindo…/)).toBeVisible();

  view.rerender(<InventoryTable p={{ ...baseState, detailOpen: true }} />);
  expect(screen.queryByText(/Abrindo…/)).toBeNull();
  view.rerender(<InventoryTable p={{ ...baseState, detailOpen: false }} />);
  vi.useFakeTimers();
  try {
    fireEvent.doubleClick(screen.getByText('RB4011-TQ'));
    expect(screen.getByText(/Abrindo…/)).toBeVisible();
    act(() => vi.advanceTimersByTime(10000));
  } finally {
    vi.useRealTimers();
  }
  expect(screen.queryByText(/Abrindo…/)).toBeNull();
});
