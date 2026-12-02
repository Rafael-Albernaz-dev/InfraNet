import { act, cleanup, renderHook } from '@testing-library/react';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { access } from '../../platform/wails/presentation';
import { initial, useAccessSession, useStatusPoll } from './access-session';

vi.mock('../../platform/wails/presentation', async () =>
  (await import('../../shared/testing/presentation-mock')).presentationMock({}),
);

const status = vi.mocked(access.status);
const active = { ...initial, code: 'OK', authenticated: true };
const noop = () => {};
const advance = (ms: number) => act(() => vi.advanceTimersByTimeAsync(ms));

beforeEach(() => {
  vi.useFakeTimers();
  status.mockReset().mockResolvedValue(active);
});

afterEach(() => {
  cleanup();
  vi.useRealTimers();
});

it.each(['BUSY', 'DEADLINE_EXCEEDED', 'exception'])(
  'keeps the session connected through one %s between successful polls',
  async (code) => {
    const { result } = renderHook(() => useAccessSession(noop, noop));
    await advance(0);
    expect(result.current.connected).toBe(true);
    if (code === 'exception')
      status.mockRejectedValueOnce(new Error('transport'));
    else status.mockResolvedValueOnce({ ...initial, code });
    await advance(1000);
    expect(result.current.connected).toBe(true);
    await advance(2000);
    expect(status).toHaveBeenCalledTimes(3);
    status.mockResolvedValueOnce({ ...initial, code: 'BUSY' });
    await advance(1000);
    expect(result.current.connected).toBe(true);
  },
);

it('detects a sustained transport outage and recovers within ten seconds', async () => {
  const { result } = renderHook(() => useAccessSession(noop, noop));
  await advance(0);
  expect(result.current.connected).toBe(true);
  status.mockImplementation(
    () => new Promise((resolve) => setTimeout(() => resolve(initial), 3000)),
  );
  await advance(4000);
  expect(result.current.connected).toBe(true);
  await advance(6000);
  expect(result.current.connected).toBe(false);
  expect(result.current.view.authenticated).toBe(true);

  await advance(60000);
  status.mockImplementation(
    () => new Promise((resolve) => setTimeout(() => resolve(active), 3000)),
  );
  await advance(10000);
  expect(result.current.connected).toBe(true);
});

it('detects a status waiting in the bridge queue and recovers on its next valid response', async () => {
  const { result } = renderHook(() => useAccessSession(noop, noop));
  await advance(0);
  let reply: (value: typeof active) => void = noop;
  status.mockImplementationOnce(
    () =>
      new Promise((resolve) => {
        reply = resolve;
      }),
  );

  await advance(6000);
  expect(result.current.connected).toBe(true);
  await advance(4000);
  expect(status).toHaveBeenCalledTimes(2);
  expect(result.current.connected).toBe(false);
  expect(result.current.view.authenticated).toBe(true);

  await act(async () => reply(active));
  expect(result.current.connected).toBe(true);
});

it('uses responsive collector health through a queued status call and detects a real loss', async () => {
  const working = { current: false };
  const epoch = { current: 0 };
  const setConnected = vi.fn();
  const { result } = renderHook(() =>
    useStatusPoll(working, epoch, noop, setConnected, noop),
  );
  await advance(0);
  status.mockImplementation(() => new Promise(() => {}));
  for (let i = 0; i < 3; i++) {
    act(() => result.current());
    await advance(5000);
  }
  expect(setConnected).not.toHaveBeenCalledWith(false);

  await advance(4000);
  expect(setConnected).toHaveBeenLastCalledWith(false);
  expect(status).toHaveBeenCalledTimes(2);
  act(() => result.current());
  expect(setConnected).toHaveBeenLastCalledWith(true);
});

it('clears the authenticated session on an explicit unauthenticated response', async () => {
  const { result } = renderHook(() => useAccessSession(noop, noop));
  await advance(0);
  expect(result.current.view.authenticated).toBe(true);
  status.mockResolvedValue({ ...initial, code: 'UNAUTHENTICATED' });
  await advance(1000);
  expect(result.current.view.authenticated).toBe(false);
});
