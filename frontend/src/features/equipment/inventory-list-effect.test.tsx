import { act, render, renderHook } from '@testing-library/react';
import { useRef, useState } from 'react';
import { expect, it, vi } from 'vitest';
import { equipmentAPI } from '../../platform/wails/presentation';
import { data, device } from '../../shared/testing/equipment-test-fixture';
import { latestSavedReading } from './equipment-reading-format';
import { useDeviceListEffect } from './inventory-list-effect';

vi.mock('../../platform/wails/presentation', async () =>
  (await import('../../shared/testing/presentation-mock')).presentationMock({}),
);

it('updates the open concentrator with the scheduled sample returned by inventory polling', async () => {
  vi.useFakeTimers();
  const now = new Date('2026-11-26T12:00:00Z');
  vi.setSystemTime(now);
  const initial = {
    ...device,
    live: { at: now.toISOString(), cpu: 0, uptime_seconds: 12, fault: '' },
  };
  const next = {
    ...initial,
    live: { ...initial.live, at: '2026-11-26T12:00:05Z', cpu: 2 },
  };
  vi.mocked(equipmentAPI.list)
    .mockResolvedValueOnce(data([initial]))
    .mockResolvedValue(data([next]));
  const { container: node } = render(<div />);
  const noop = () => {};
  try {
    const { result, unmount } = renderHook(() => {
      const [selected, setSelected] = useState<typeof device | undefined>(
        initial,
      );
      const generationRef = useRef(0);
      useDeviceListEffect({
        inventoryNode: node,
        profile: 'X',
        activation: 'a',
        search: '',
        cursor: 0,
        inactive: false,
        roleFilter: '',
        blockFilter: '',
        modelFilter: '',
        stateFilter: '',
        setPulseReading: noop,
        setBlocks: noop,
        setGroups: noop,
        setModels: noop,
        connected: true,
        refresh: 0,
        generationRef,
        setListError: noop,
        setDevices: noop,
        setSelected,
        setTotal: noop,
        setNext: noop,
        setVault: noop,
        setReady: noop,
      });
      return selected;
    });
    await act(() => vi.advanceTimersByTimeAsync(1));
    expect(latestSavedReading(result.current!).cpu).toBe(0);
    await act(() => vi.advanceTimersByTimeAsync(5000));
    expect(latestSavedReading(result.current!)).toMatchObject({
      at: next.live.at,
      cpu: 2,
    });
    unmount();
  } finally {
    vi.useRealTimers();
  }
});
