import { useScreenActive } from '../../shared/screen-visibility';
import { retryReadStatus } from './pppoe-read-status-retry';
import { cancelRead, pageRead } from './pppoe-read-cancel';
import { useReadLifetime } from './pppoe-read-lifetime';
import {
  useCallback,
  useEffect,
  useLayoutEffect,
  useMemo,
  useReducer,
  useRef,
  useState,
} from 'react';
import { initialReadState, readReducer } from './pppoe-read-machine';
import type { ReadEvent } from './pppoe-read-machine';
import { canResumeTraffic, createReadLifecycle } from './pppoe-read-lifecycle';
import type { ReadContext } from './pppoe-read-lifecycle';
import type { PPReadPanelProps } from './pppoe-read-props';
import { startRead } from './pppoe-read-start';
import { pollRead } from './pppoe-read-poll';
import { releaseRead } from './pppoe-read-cancel';
import { onlineRowsKey } from './pppoe-read-request';
import { scheduleTraffic, trafficFailed } from './use-traffic-renewal';
import { RadioModes } from '../equipment/radio-contract';
function useReadClock(c: ReadContext, job: string, scope: string) {
  useEffect(() => {
    if (scope !== RadioModes.live && scope !== 'traffic') return;
    if (!job && scope === RadioModes.live) return;
    const tick = () => {
      const now = performance.now(),
        values = { sampleAge: Math.max(0, now - c.life.current.sampleClock) };
      c.send({ type: 'metadata', values });
      if (
        scope === RadioModes.live &&
        job &&
        now - c.life.current.liveStarted >= 60000
      ) {
        c.send({ type: 'metadata', values: { deadlineReached: true } });
        clearInterval(timer);
      }
    };
    const timer = setInterval(tick, 1000),
      initial = setTimeout(tick, 0);
    return () => {
      clearInterval(timer);
      clearTimeout(initial);
    };
  }, [c, job, scope]);
}
function automaticTraffic(c: ReadContext, rowsKey: string) {
  const l = c.life.current;
  const p = c.latest.current;
  if (p.automaticLive && (l.activeJob || l.operation)) {
    if (!p.rows.length) {
      void releaseRead(c).catch(() => {});
      return;
    }
    if (l.targetRowsKey !== rowsKey) {
      void switchLiveRows(c, rowsKey);
    }
    return;
  }
  if (l.renewalTimer !== undefined || !canResumeTraffic(c)) return;
  l.automaticStarted = true;
  void c.start(p.automaticLive ? RadioModes.live : 'traffic', true);
}
async function switchLiveRows(c: ReadContext, rowsKey: string) {
  try {
    if (!(await releaseRead(c))) return;
  } catch {
    return;
  }
  const p = c.latest.current;
  if (onlineRowsKey(p.rows) !== rowsKey || !canResumeTraffic(c)) return;
  c.life.current.automaticStarted = true;
  void c.start(RadioModes.live, true);
}
function useAutomaticTraffic(c: ReadContext, p: PPReadPanelProps) {
  const active = useScreenActive();
  const {
    profile,
    activation,
    traffic,
    automaticLive,
    blocked,
    rows,
    observation,
  } = p;
  const liveObservation = traffic || automaticLive ? observation : undefined;
  const rowsKey = onlineRowsKey(rows);
  useEffect(() => {
    if (!active) return;
    automaticTraffic(c, rowsKey);
  }, [
    active,
    c,
    profile,
    activation,
    traffic,
    automaticLive,
    blocked,
    rowsKey,
    liveObservation,
  ]);
}
export function usePPPoEReadJob(p: PPReadPanelProps) {
  const [state, dispatch] = useReducer(readReducer, initialReadState);
  const snapshot = useRef(state),
    latest = useRef(p),
    life = useRef(createReadLifecycle());
  useLayoutEffect(() => {
    latest.current = p;
  }, [p]);
  const send = useCallback((e: ReadEvent) => {
    snapshot.current = readReducer(snapshot.current, e);
    dispatch(e);
  }, []);
  const context = useMemo(() => {
    const c: ReadContext = {
      life,
      latest,
      state: snapshot,
      send,
      start: (mode, preserve) => startRead(c, mode, preserve),
      schedule: (delay) => scheduleTraffic(c, delay),
      failed: (code) => trafficFailed(c, code),
    };
    return c;
  }, [send]);
  useReadLifetime(context, p);
  useAutomaticTraffic(context, p);
  useEffect(() => {
    if (!state.job) return;
    void pollRead(context, context.life.current.jobGeneration);
    return () => clearTimeout(context.life.current.pollTimer);
  }, [context, state.job, state.pollRetry]);
  useReadClock(context, state.job, state.scope);
  const actions = useMemo(
    () => ({
      start: (mode: string, preserve?: boolean) =>
        context.start(mode, preserve),
      cancel: () => cancelRead(context),
      page: (cursor: string) => pageRead(context, cursor),
      retryPoll: (value: React.SetStateAction<number>) =>
        retryReadStatus(context, value),
    }),
    [context],
  );
  const [doc, setDoc] = useState<Document | null>(null);
  const setRoot = useCallback((node: HTMLElement | null) => {
    if (node) {
      life.current.hidden = node.ownerDocument.visibilityState === 'hidden';
      setDoc(node.ownerDocument);
    }
  }, []);
  return { state, context, actions, doc, setRoot };
}
