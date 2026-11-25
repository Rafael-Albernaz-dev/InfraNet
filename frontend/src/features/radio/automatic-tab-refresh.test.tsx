import { act, render, renderHook } from '@testing-library/react';
import { afterEach, expect, it, vi } from 'vitest';
import {
  RadioCodes,
  RadioFamilies,
  RadioModes,
  RadioRoles,
} from '../equipment/radio-contract';
import { useCPEReadingRefresh } from './automatic-tab-refresh';
import type { RadioEquipmentState } from './radio-equipment-state';

afterEach(() => {
  vi.useRealTimers();
  vi.restoreAllMocks();
});

it('refreshes CPE Resumo and Enlace every two seconds and stops after a refused credential', () => {
  vi.useFakeTimers();
  const { container } = render(<div />);
  vi.spyOn(container.ownerDocument, 'visibilityState', 'get').mockReturnValue(
    'visible',
  );
  const root = { current: container };
  const start = vi.fn();
  const device = {
    id: 'radio-1',
    role: RadioRoles.cpe,
    fingerprint: 'pinned',
    revision: 2,
  };
  const state = {
    profile: 'profile',
    activation: 'activation',
    device,
    currentDevice: device,
    radio: { start, busy: false },
  } as unknown as RadioEquipmentState;
  const { rerender } = renderHook(
    ({ state, tab }) => useCPEReadingRefresh(state, true, tab, root),
    { initialProps: { state, tab: 'Resumo' } },
  );

  act(() => vi.advanceTimersByTime(1999));
  expect(start).not.toHaveBeenCalled();
  act(() => vi.advanceTimersByTime(1));
  expect(start).toHaveBeenCalledWith(
    RadioModes.cpeRefresh,
    RadioFamilies.standalone,
    'background',
  );
  rerender({ state, tab: 'Enlace' });
  act(() => vi.advanceTimersByTime(2000));
  expect(start).toHaveBeenCalledTimes(2);

  const refused = {
    code: RadioCodes.REMOTE_AUTH_FAILED,
    device_revision: device.revision,
  } as NonNullable<RadioEquipmentState['currentDevice']['last_attempt']>;
  rerender({
    state: {
      ...state,
      currentDevice: { ...state.currentDevice, last_attempt: refused },
    },
    tab: 'Enlace',
  });
  act(() => vi.advanceTimersByTime(6000));
  expect(start).toHaveBeenCalledTimes(2);
});
