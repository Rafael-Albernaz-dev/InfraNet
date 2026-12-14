import {
  screenReadProgress,
  startScreenRead,
} from '../../shared/read-deadline';
import {
  useScreenActive,
  useScreenPreload,
} from '../../shared/screen-visibility';
import { useCallback, useEffect, useRef, useState } from 'react';
import {
  pppoeReadAPI as api,
  type PPReadResult,
  type PPResult,
} from '../../platform/wails/presentation';
import { ppReadMessage } from './pppoe-context-actions';
import { rememberPoolSample } from './pppoe-pool-samples';

export type ConcRequest = {
  profile: string;
  activation: string;
  deviceId: string;
  revision: number;
  scope: string;
  addressQuery?: string;
};

type Ticket = ConcRequest & { operation: string };
type Reading =
  | { state: 'loading' }
  | { state: 'ready'; result: PPReadResult }
  | { state: 'failed'; code: string; reason?: string };

function ownResponse(request: Ticket, response: PPResult) {
  return (
    response.profile_id === request.profile &&
    response.activation_id === request.activation
  );
}

async function release(request: Ticket) {
  // The bridge can throw synchronously while the window is disconnecting.
  await (async () => {
    await api.cancelOperation(
      request.profile,
      request.activation,
      request.deviceId,
      request.operation,
    );
  })().catch(() => {});
}

function failed(code: string, reason?: string): Reading {
  return { state: 'failed', code, reason };
}

async function waitForStatus(signal: AbortSignal) {
  if (signal.aborted) return;
  await new Promise<void>((resolve) => {
    const done = () => {
      clearTimeout(timer);
      signal.removeEventListener('abort', done);
      resolve();
    };
    const timer = setTimeout(done, 350);
    signal.addEventListener('abort', done, { once: true });
  });
}

async function status(
  request: Ticket,
  id: string,
  signal: AbortSignal,
): Promise<Reading> {
  while (!signal.aborted) {
    const response = await api.status(request.profile, request.activation, id);
    if (!ownResponse(request, response)) return failed('PROFILE_CHANGED');
    const job = response.data?.job;
    if (response.code !== 'OK' || !job)
      return failed(response.code, response.error?.reason);
    if (job.state === 'RUNNING') {
      await waitForStatus(signal);
      continue;
    }
    if (job.state !== 'SUCCEEDED' || job.code !== 'OK')
      return failed(job.code, response.error?.reason);
    const result = response.data?.read;
    if (result?.scope !== request.scope) return failed('SERVICE_UNAVAILABLE');
    return { state: 'ready', result };
  }
  return failed('CANCELLED');
}

async function start(request: Ticket, signal: AbortSignal): Promise<Reading> {
  const response = await api.start(
    request.profile,
    request.activation,
    request.deviceId,
    request.operation,
    request.scope,
    request.addressQuery ?? '',
    [],
    request.revision,
  );
  if (signal.aborted) {
    await release(request);
    return failed('CANCELLED');
  }
  if (!ownResponse(request, response)) return failed('PROFILE_CHANGED');
  const id = response.data?.job?.id;
  if (response.code !== 'OK' || !id)
    return failed(response.code, response.error?.reason);
  return status(request, id, signal);
}

type Samples = Record<string, Reading & { previous?: PPReadResult }>;

function interval(scope: string) {
  if (scope === 'ap-access-list') return 10000;
  return [
    'conc-health',
    'conc-summary',
    'conc-resources',
    'conc-cores',
    'conc-physical',
    'conc-radius-live',
    'conc-users-live',
    'conc-firewall-filter',
    'conc-firewall-nat',
    'conc-firewall-mangle',
  ].includes(scope)
    ? 2000
    : 10000;
}

type Schedule = { scope: string; due: number; interval: number };

function watchConcentrator(
  doc: Document,
  request: ConcRequest,
  options: {
    secondary?: string;
    once?: boolean;
    progress: (elapsed: number) => void;
  },
  receive: (scope: string, value: Reading) => void,
) {
  const controller = new AbortController();
  const queue: Schedule[] = [
    request.scope,
    ...(options.secondary ? [options.secondary] : []),
  ].map((scope) => ({ scope, due: Date.now(), interval: interval(scope) }));
  let current: Ticket | undefined;
  let stopRead: (() => void) | undefined;
  let timer: ReturnType<typeof setTimeout>;
  const schedule = () => {
    clearTimeout(timer);
    if (
      current ||
      controller.signal.aborted ||
      doc.visibilityState === 'hidden'
    )
      return;
    queue.sort((a, b) => a.due - b.due);
    const next = queue[0];
    if (!next || !Number.isFinite(next.due)) return;
    timer = setTimeout(
      () => {
        void read(next);
      },
      Math.max(0, next.due - Date.now()),
    );
  };
  const read = async (next: Schedule) => {
    const ticket = {
      ...request,
      scope: next.scope,
      operation: crypto.randomUUID(),
    };
    current = ticket;
    const started = Date.now();
    const pending = startScreenRead(
      (signal) => start(ticket, signal),
      options.progress,
    );
    stopRead = pending.stop;
    const result = await pending.result.catch(() =>
      failed('SERVICE_UNAVAILABLE'),
    );
    if (controller.signal.aborted) return;
    if (result) {
      options.progress(0);
      if (result.state === 'ready') rememberPoolSample(ticket, result.result);
      receive(ticket.scope, result);
    }
    if (
      result?.state === 'ready' &&
      result.result.availability?.cadence === '10s'
    )
      next.interval = 10000;
    next.due = options.once && result ? Infinity : started + next.interval;
    const cancelling = startScreenRead(
      () => release(ticket),
      () => {},
    );
    stopRead = cancelling.stop;
    await cancelling.result;
    if (controller.signal.aborted) return;
    current = undefined;
    schedule();
  };
  schedule();
  doc.addEventListener('visibilitychange', schedule);
  return {
    refresh() {
      stopRead?.();
      for (const item of queue)
        if (item.scope !== current?.scope) item.due = Date.now();
      schedule();
    },
    stop() {
      doc.removeEventListener('visibilitychange', schedule);
      clearTimeout(timer);
      controller.abort();
      stopRead?.();
      if (current) void release(current);
    },
  };
}

export function useConcentratorJob(
  { profile, activation, deviceId, revision, scope, addressQuery }: ConcRequest,
  secondary?: string,
  once?: boolean,
) {
  const active = useScreenActive();
  const preload = useScreenPreload();
  const run = active || preload;
  const runOnce = Boolean(once || (!active && preload));
  const [elapsed, setElapsed] = useState(0);
  const [samples, setSamples] = useState<Samples>({});
  const root = useRef<HTMLDivElement>(null);
  const refreshRef = useRef<() => void>(undefined);
  useEffect(() => {
    const doc = root.current?.ownerDocument;
    if (!doc || !run) return;
    const watcher = watchConcentrator(
      doc,
      { profile, activation, deviceId, revision, scope, addressQuery },
      { secondary, once: runOnce, progress: setElapsed },
      (key, reading) =>
        setSamples((current) => {
          const old = current[key];
          const previous = old?.state === 'ready' ? old.result : old?.previous;
          return { ...current, [key]: { ...reading, previous } };
        }),
    );
    refreshRef.current = watcher.refresh;
    return watcher.stop;
  }, [
    run,
    profile,
    activation,
    deviceId,
    revision,
    scope,
    secondary,
    addressQuery,
    runOnce,
  ]);
  const refresh = useCallback(() => refreshRef.current?.(), []);
  return {
    root,
    samples,
    refresh,
    readStatus: { ...screenReadProgress(elapsed), retry: refresh },
  };
}

export function concentratorFailure(code: string) {
  return ppReadMessage(code);
}
