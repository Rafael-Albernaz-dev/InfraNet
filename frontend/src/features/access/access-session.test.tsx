import {
  act,
  cleanup,
  fireEvent,
  render,
  renderHook,
} from '@testing-library/react';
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

let doc: Document;

beforeEach(() => {
  vi.useFakeTimers();
  doc = render(null).container.ownerDocument;
  status.mockReset().mockResolvedValue(active);
});

afterEach(() => {
  cleanup();
  vi.useRealTimers();
});

it.each(['BUSY', 'DEADLINE_EXCEEDED', 'exception'])(
  'keeps the session connected through one %s between successful polls',
  async (code) => {
    const { result } = renderHook(() => useAccessSession(noop, noop, doc));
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
  const { result } = renderHook(() => useAccessSession(noop, noop, doc));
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
  const { result } = renderHook(() => useAccessSession(noop, noop, doc));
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
    useStatusPoll({ working, epoch }, noop, setConnected, noop, doc),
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

it('reads the session as soon as the collector answers after failures', async () => {
  const refs = { working: { current: false }, epoch: { current: 0 } };
  const accept = vi.fn();
  const { result } = renderHook(() =>
    useStatusPoll(refs, accept, noop, noop, doc),
  );
  await advance(0);
  status.mockRejectedValue(new Error('collector stopped'));
  await advance(3000);
  status.mockClear();
  accept.mockClear();

  const back = { ...active, instance_id: 'restarted' };
  status.mockResolvedValue(back);
  act(() => result.current());
  await advance(0);
  expect(status).toHaveBeenCalledOnce();
  expect(accept).toHaveBeenCalledExactlyOnceWith(back);

  act(() => result.current());
  await advance(0);
  expect(status).toHaveBeenCalledOnce();
});

it('clears the authenticated session on an explicit unauthenticated response', async () => {
  const { result } = renderHook(() => useAccessSession(noop, noop, doc));
  await advance(0);
  expect(result.current.view.authenticated).toBe(true);
  status.mockResolvedValue({ ...initial, code: 'UNAUTHENTICATED' });
  await advance(1000);
  expect(result.current.view.authenticated).toBe(false);
});

it.each(['status', 'collector'])(
  'keeps the connection through a hidden minute with a pending %s deadline',
  async (deadline) => {
    const refs = { working: { current: false }, epoch: { current: 0 } };
    const accept = vi.fn();
    const setConnected = vi.fn();
    const hidden = vi.spyOn(doc, 'hidden', 'get').mockReturnValue(false);
    const { result } = renderHook(() =>
      useStatusPoll(refs, accept, setConnected, noop, doc),
    );
    try {
      await advance(0);
      let reply: (value: typeof active) => void = noop;
      status.mockImplementationOnce(
        () =>
          new Promise((resolve) => {
            reply = resolve;
          }),
      );
      await advance(1000);
      if (deadline === 'collector') act(() => result.current());
      status.mockClear();
      accept.mockClear();

      hidden.mockReturnValue(true);
      fireEvent(doc, new Event('visibilitychange'));
      await advance(60_000);
      expect(status).not.toHaveBeenCalled();
      expect(setConnected).not.toHaveBeenCalledWith(false);

      const fresh = { ...active, heartbeat: 42 };
      status.mockResolvedValueOnce(fresh);
      hidden.mockReturnValue(false);
      fireEvent(doc, new Event('visibilitychange'));
      await advance(999);
      expect(status).toHaveBeenCalledOnce();
      expect(accept).toHaveBeenCalledExactlyOnceWith(fresh);

      await act(async () => reply({ ...initial, code: 'UNAUTHENTICATED' }));
      expect(accept).toHaveBeenCalledExactlyOnceWith(fresh);
      expect(setConnected).not.toHaveBeenCalledWith(false);
    } finally {
      hidden.mockRestore();
    }
  },
);
