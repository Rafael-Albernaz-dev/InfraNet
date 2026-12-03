import { useEffect, useReducer, useState } from 'react';
import { useScreenActive, useScreenPreload } from '../screen-visibility';
import { observeVisibleDocument } from '../observe-visible-document';
import { useLatestRef } from './use-latest-ref';

import {
  screenReadProgress,
  startScreenRead,
  type ScreenReadStatus,
} from '../read-deadline';
export {
  SCREEN_READ_DEADLINE_MS,
  type ScreenReadStatus,
} from '../read-deadline';

type Read = (current: () => boolean) => Promise<void>;
type Options = {
  doc?: Document;
  enabled: boolean;
  scope: string;
  cadence: number;
  read: Read;
  onFocus?: boolean;
};

function poll(
  doc: Document,
  cadence: number,
  read: Read,
  update: (elapsed: number) => void,
  onFocus: boolean,
) {
  return observeVisibleDocument(doc, () => {
    let pending: (() => void) | undefined;
    let timer: ReturnType<typeof setInterval> | undefined;
    let stopped = false;
    const start = () => {
      if (pending || doc.hidden || doc.visibilityState === 'hidden') return;
      const attempt = startScreenRead(
        (signal) => read(() => !signal.aborted),
        update,
      );
      pending = attempt.stop;
      const finish = () => {
        if (stopped) return;
        pending = undefined;
        if (!attempt.signal.aborted) {
          update(0);
        } else if (cadence > 0) {
          clearInterval(timer);
          timer = setInterval(start, cadence);
        }
      };
      void attempt.result.then(finish, finish);
    };
    timer = cadence > 0 ? setInterval(start, cadence) : undefined;
    start();
    if (onFocus) doc.defaultView?.addEventListener('focus', start);
    doc.addEventListener('visibilitychange', start);
    return () => {
      stopped = true;
      if (onFocus) doc.defaultView?.removeEventListener('focus', start);
      doc.removeEventListener('visibilitychange', start);
      clearInterval(timer);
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
}: Options): ScreenReadStatus {
  const active = useScreenActive();
  const preload = useScreenPreload();
  const latest = useLatestRef(read);
  const [attempt, retry] = useReducer((n: number) => n + 1, 0);
  const [progress, setProgress] = useState({ scope, attempt, elapsed: 0 });
  const run = active || preload;
  const effectiveCadence = active ? cadence : 0;
  useEffect(() => {
    if (!doc || !enabled || !run) return;
    return poll(
      doc,
      effectiveCadence,
      (current) => latest.current(current),
      (elapsed) => {
        setProgress((previous) =>
          previous.scope === scope &&
          previous.attempt === attempt &&
          previous.elapsed === elapsed
            ? previous
            : { scope, attempt, elapsed },
        );
      },
      active && onFocus,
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
    onFocus,
  ]);
  const elapsed =
    progress.scope === scope && progress.attempt === attempt
      ? progress.elapsed
      : 0;
  return { ...screenReadProgress(elapsed), retry };
}
