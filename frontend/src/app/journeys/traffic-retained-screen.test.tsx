import { act, render } from '@testing-library/react';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { PPPoEReadPanel } from '../../features/pppoe/pppoe-diagnostics';
import { pppoeReadAPI } from '../../platform/wails/presentation';
import type { Device } from '../../features/equipment/equipment-api';
import { ScreenVisibility } from '../../shared/screen-visibility';
vi.mock('../../platform/wails/presentation', async () =>
  (await import('../../shared/testing/presentation-mock')).presentationMock({}),
);
const result = (data = {}) => ({
  code: 'OK',
  profile_id: 'company',
  activation_id: 'active',
  data: { total: 0, ...data },
});
function Screen({ active, live }: { active: boolean; live?: boolean }) {
  return (
    <ScreenVisibility.Provider value={active}>
      <PPPoEReadPanel
        profile="company"
        activation="active"
        device={{ id: 'router', revision: 1 } as Device}
        observation="saved"
        rows={['row']}
        traffic={!live}
        automaticLive={live}
        panel
      />
    </ScreenVisibility.Provider>
  );
}
const settle = (ms = 1) =>
  act(async () => {
    await vi.advanceTimersByTimeAsync(ms);
  });
beforeEach(() => {
  vi.useFakeTimers();
  const running = result({
    job: { id: 'traffic', state: 'RUNNING', code: 'OK' },
  });
  vi.mocked(pppoeReadAPI.start).mockResolvedValue(running);
  vi.mocked(pppoeReadAPI.status).mockResolvedValue(running);
  vi.mocked(pppoeReadAPI.cancel).mockResolvedValue(result());
});
afterEach(() => {
  vi.useRealTimers();
  vi.resetAllMocks();
});

// The collector admits one live read per device, so a kept screen must free it.
it('frees the live read when its screen is kept behind another and resumes on return', async () => {
  const view = render(<Screen active />);
  await settle();
  expect(pppoeReadAPI.start).toHaveBeenCalledTimes(1);

  view.rerender(<Screen active={false} />);
  await settle();
  expect(pppoeReadAPI.cancel).toHaveBeenCalledWith(
    'company',
    'active',
    'traffic',
  );
  vi.mocked(pppoeReadAPI.status).mockClear();
  await settle(60000);
  expect(pppoeReadAPI.status).not.toHaveBeenCalled();
  expect(pppoeReadAPI.start).toHaveBeenCalledTimes(1);

  view.rerender(<Screen active />);
  await settle();
  expect(pppoeReadAPI.start).toHaveBeenCalledTimes(2);
});

it('resumes on return even when the release was not confirmed', async () => {
  const view = render(<Screen active />);
  await settle();
  vi.mocked(pppoeReadAPI.cancel).mockRejectedValueOnce(new Error('timeout'));
  view.rerender(<Screen active={false} />);
  await settle();
  view.rerender(<Screen active />);
  await settle();
  expect(pppoeReadAPI.start).toHaveBeenCalledTimes(2);
});

it('repeats the cancel that was lost when the view closed', async () => {
  const view = render(<Screen active />);
  await settle();
  vi.mocked(pppoeReadAPI.cancel).mockRejectedValue(new Error('timeout'));
  view.unmount();
  await settle(10000);
  expect(pppoeReadAPI.cancel).toHaveBeenCalledTimes(2);
});

it('repeats the lost cancel while the screen stays behind another', async () => {
  const view = render(<Screen active />);
  await settle();
  vi.mocked(pppoeReadAPI.cancel).mockResolvedValueOnce({
    ...result(),
    code: 'DEADLINE_EXCEEDED',
  });
  view.rerender(<Screen active={false} />);
  await settle(5000);
  expect(pppoeReadAPI.cancel).toHaveBeenCalledTimes(2);
});

it('asks for the new observation as soon as the live read finds it replaced', async () => {
  const replaced = vi.fn();
  vi.mocked(pppoeReadAPI.start).mockResolvedValue({
    ...result(),
    code: 'OBSERVATION_UNAVAILABLE',
  });
  vi.mocked(pppoeReadAPI.cancelOperation).mockResolvedValue(result());
  const panel = (observation: string) => (
    <PPPoEReadPanel
      profile="company"
      activation="active"
      device={{ id: 'router', revision: 1 } as Device}
      observation={observation}
      rows={['row']}
      automaticLive
      onObservationReplaced={replaced}
      panel
    />
  );
  const view = render(panel('old'));
  await settle(30000);
  expect(replaced).toHaveBeenCalledOnce();
  expect(pppoeReadAPI.start).toHaveBeenCalledOnce();

  view.rerender(panel('new'));
  await settle();
  expect(pppoeReadAPI.start).toHaveBeenCalledTimes(2);
});

it('keeps handing the live read over after many returns to the screen', async () => {
  const view = render(<Screen active live />);
  await settle();
  for (let visit = 1; visit <= 8; visit++) {
    view.rerender(<Screen active={false} live />);
    await settle();
    vi.mocked(pppoeReadAPI.start)
      .mockClear()
      .mockResolvedValueOnce({ ...result(), code: 'BUSY' });
    view.rerender(<Screen active live />);
    await settle(1000);
    expect(pppoeReadAPI.start).toHaveBeenCalledTimes(2);
  }
});

it('lets an unconfirmed read go and resumes after a long time behind another screen', async () => {
  const view = render(<Screen active />);
  await settle();
  vi.mocked(pppoeReadAPI.cancel).mockResolvedValue({
    ...result(),
    code: 'DEADLINE_EXCEEDED',
  });
  view.rerender(<Screen active={false} />);
  await settle(60000);
  vi.mocked(pppoeReadAPI.cancel).mockResolvedValue({
    ...result(),
    code: 'PROFILE_CHANGED',
  });
  view.rerender(<Screen active />);
  await settle(1000);
  expect(pppoeReadAPI.start).toHaveBeenCalledTimes(2);
});
