import { useEffect, useReducer, useRef, useState } from 'react';
import { useScreenActive, useScreenPreload } from '../screen-visibility';
import { observeVisibleDocument } from '../observe-visible-document';
import { useLatestRef } from './use-latest-ref';
import { waitForReadRetry } from '../read-retry';

import {
  screenReadProgress,
  startScreenRead,
  type ScreenReadStatus,
} from '../read-deadline';
export {
  SCREEN_READ_DEADLINE_MS,
  type ScreenReadStatus,
} from '../read-deadline';

type Read = (current: () => boolean) => Promise<void | 'retry'>;
type Options = {
  doc?: Document;
  enabled: boolean;
  scope: string;
  cadence: number;
  read: Read;
  onFocus?: boolean;
  onTimeout?: () => void;
  keepFreshOnResume?: boolean;
  retryAfterTimeout?: boolean;
};

type Timing = {
  cadence: number;
  delay: number;
  onFocus: boolean;
  retryAfterTimeout: boolean;
};

async function runReadAttempt(
  read: Read,
  signal: AbortSignal,
  cadence: number,
) {
  const current = () => !signal.aborted;
  while (current()) {
    if ((await read(current)) !== 'retry') return;
    await waitForReadRetry(Math.min(cadence || 2000, 2000), signal);
  }
}

function poll(
  doc: Document,
  timing: Timing,
  read: Read,
  update: (elapsed: number) => void,
) {
  const { cadence, delay, onFocus } = timing;
  return observeVisibleDocument(doc, () => {
    let pending: (() => void) | undefined;
    let timer: ReturnType<typeof setInterval> | undefined;
    let first: ReturnType<typeof setTimeout> | undefined;
    let stopped = false;
    const start = () => {
      if (pending || doc.hidden || doc.visibilityState === 'hidden') return;
      const attempt = startScreenRead(
        (signal) => runReadAttempt(read, signal, cadence),
        update,
      );
      pending = attempt.stop;
      const finish = () => {
        if (stopped || pending !== attempt.stop) return;
        pending = undefined;
        if (!attempt.signal.aborted) {
          update(0);
        } else if (cadence > 0) {
          clearInterval(timer);
          timer = setInterval(start, cadence);
        } else if (timing.retryAfterTimeout) {
          first = setTimeout(start, 2000);
        }
      };
      void attempt.result.then(finish, finish);
    };
    const recover = () => {
      if (!cadence && !timing.retryAfterTimeout) return;
      pending?.();
      pending = undefined;
      clearTimeout(first);
      clearInterval(timer);
      update(0);
      begin();
    };
    const begin = () => {
      timer = cadence > 0 ? setInterval(start, cadence) : undefined;
      start();
    };
    if (delay > 0) first = setTimeout(begin, delay);
    else begin();
    if (onFocus) doc.defaultView?.addEventListener('focus', start);
    doc.addEventListener('visibilitychange', start);
    doc.addEventListener('collector-recovered', recover);
    return () => {
      stopped = true;
      if (onFocus) doc.defaultView?.removeEventListener('focus', start);
      doc.removeEventListener('visibilitychange', start);
      doc.removeEventListener('collector-recovered', recover);
      clearInterval(timer);
      clearTimeout(first);
      pending?.();
    };
  });
}

export function useScreenRead({
  doc,
  enabled,
  scope,
  cadence,
  read,
  onFocus = false,
  onTimeout,
  keepFreshOnResume = false,
  retryAfterTimeout = false,
}: Options): ScreenReadStatus {
  const active = useScreenActive();
  const preload = useScreenPreload();
  const latest = useLatestRef(read);
  const latestTimeout = useLatestRef(onTimeout);
  const completed = useRef<{ scope: string; attempt: number; at: number }>(
    undefined,
  );
  const [attempt, retry] = useReducer((n: number) => n + 1, 0);
  const [progress, setProgress] = useState({ scope, attempt, elapsed: 0 });
  const run = active || preload;
  const effectiveCadence = active ? cadence : 0;
  useEffect(() => {
    if (!doc || !enabled || !run) return;
    const last = completed.current;
    const delay =
      keepFreshOnResume && last?.scope === scope && last.attempt === attempt
        ? Math.max(0, effectiveCadence - (performance.now() - last.at))
        : 0;
    return poll(
      doc,
      {
        cadence: effectiveCadence,
        delay,
        onFocus: active && onFocus,
        retryAfterTimeout: active && retryAfterTimeout,
      },
      async (current) => {
        const at = performance.now();
        const result = await latest.current(current);
        if (result !== 'retry' && keepFreshOnResume && current())
          completed.current = { scope, attempt, at };
        return result;
      },
      (elapsed) => {
        if (screenReadProgress(elapsed).timedOut) latestTimeout.current?.();
        setProgress((previous) =>
          previous.scope === scope &&
          previous.attempt === attempt &&
          previous.elapsed === elapsed
            ? previous
            : { scope, attempt, elapsed },
        );
      },
    );
  }, [
    doc,
    enabled,
    run,
    active,
    scope,
    effectiveCadence,
    attempt,
    latest,
    latestTimeout,
    onFocus,
    keepFreshOnResume,
    retryAfterTimeout,
  ]);
  const elapsed =
    progress.scope === scope && progress.attempt === attempt
      ? progress.elapsed
      : 0;
  return { ...screenReadProgress(elapsed), retry };
}
