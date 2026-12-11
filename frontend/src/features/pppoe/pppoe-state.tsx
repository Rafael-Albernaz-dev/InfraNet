import { savedReadFailed } from './saved-ppp-read';
import { useScreenRead } from '../../shared/hooks/use-screen-read';
import { isTransientRead } from '../../shared/read-retry';
import { useSavedSessions } from './use-saved-sessions';
import { useLatestRef } from '../../shared/hooks/use-latest-ref';
import {
  useCallback,
  useEffect,
  useLayoutEffect,
  useRef,
  useState,
} from 'react';
import type { Device } from '../equipment/equipment-api';
import { equipmentMessage } from '../equipment/equipment-api';
import { pendingPPPoE as pending } from '../access/equipment-receipts';
import { useEquipmentSnapshot } from '../equipment/equipment-snapshot';
import {
  createUpdateHandler,
  pppoeErrorMessage,
} from './pppoe-context-actions';
import { usePPPoEInitialLoad } from './pppoe-initial-load';
import type { PPPoETab } from './pppoe-view-state';
import { usePPPoEViewState } from './pppoe-view-state';
import type { PPResult } from '../../platform/wails/presentation';
import type { PPQuery } from '../../platform/wails/pppoe-types';
import { pppoeAPI as api } from '../../platform/wails/presentation';
export type { PPPoETab } from './pppoe-view-state';

export type PPPoERefs = {
  detailTriggerRef: React.MutableRefObject<HTMLElement | null>;
  detailHeadingRef: React.RefObject<HTMLHeadingElement | null>;
  focusedControlRef: React.MutableRefObject<HTMLElement | null>;
  searchControlRef: React.RefObject<HTMLInputElement | null>;
  exportControlRef: React.RefObject<HTMLButtonElement | null>;
  csvExportControlRef: React.RefObject<HTMLButtonElement | null>;
  exportFocusRef: React.MutableRefObject<'sanitized' | 'operational' | ''>;
  lifeRef: React.MutableRefObject<{ generation: number }>;
  primaryRef: React.RefObject<HTMLButtonElement | null>;
  workspaceRef: React.RefObject<HTMLElement | null>;
  detailIntentRef: React.MutableRefObject<number>;
};

type ViewState = ReturnType<typeof usePPPoEViewState>;
export type SharedCtx = ViewState &
  PPPoERefs & {
    context: string;
    owner: string;
    profile: string;
    activation: string;
    device: Device;
    valid: (g: number, r: PPResult) => boolean;
    doc?: Document;
  };
function clearPPPoEPage(p: SharedCtx, state: 'idle' | 'loading') {
  p.setRows([]);
  p.setNext('');
  p.setTotal(0);
  p.setPageState(state);
}
function applyPPPoEPage(p: SharedCtx, r: PPResult) {
  p.setPageState('ready');
  p.setRows(r.data?.rows || []);
  p.setOptions(r.data?.options || {});
  p.setNext(r.data?.next_cursor || '');
  p.setTotal(r.data?.total || 0);
}
async function loadPPPoEPageData(
  p: SharedCtx,
  resetScope: boolean,
  alive: () => boolean,
  generation: number,
) {
  const { current, query, cursor, tab, profile, activation } = p;
  if (!current || tab !== 'sessions') {
    clearPPPoEPage(p, 'idle');
    return;
  }
  if (resetScope) clearPPPoEPage(p, 'loading');
  const r = await api.list(
    profile,
    activation,
    p.device.id,
    current.observation_id,
    query,
    cursor,
  );
  if (
    alive() &&
    generation === p.lifeRef.current.generation &&
    (isTransientRead(r.code) || p.valid(generation, r))
  )
    return r;
}
function usePPPoEPageLoad(p: SharedCtx, listVisible: boolean) {
  const { context, current, query, cursor, tab, lifeRef } = p;
  const scopeRef = useRef('');
  const [completedContext, setCompletedContext] = useState('');
  const scopeKey = JSON.stringify([context, tab, query, cursor]);
  const outcome = useRef({ scope: '', good: false, failures: 0 });
  const [failure, setFailure] = useState<{ scope: string; code: string }>();
  const failed = (code: string) => {
    if (outcome.current.scope !== scopeKey)
      outcome.current = { scope: scopeKey, good: false, failures: 0 };
    if (savedReadFailed(++outcome.current.failures, outcome.current.good)) {
      setFailure({ scope: scopeKey, code });
      p.setPageState('error');
    }
  };
  const readStatus = useScreenRead({
    doc: p.doc,
    enabled: listVisible && Boolean(current && tab === 'sessions'),
    scope: JSON.stringify([scopeKey, current?.observation_id]),
    cadence: 5000,
    onTimeout: () => failed('DEADLINE_EXCEEDED'),
    read: async (accept) => {
      const resetScope = scopeRef.current !== scopeKey;
      scopeRef.current = scopeKey;
      const generation = lifeRef.current.generation;
      try {
        const result = await loadPPPoEPageData(
          p,
          resetScope,
          accept,
          generation,
        );
        if (!result) return;
        if (isTransientRead(result.code)) return 'retry';
        if (result.code !== 'OK') {
          failed(result.code);
          return;
        }
        outcome.current = { scope: scopeKey, good: true, failures: 0 };
        setFailure(undefined);
        applyPPPoEPage(p, result);
        setCompletedContext(context);
      } catch {
        if (accept()) failed('UNAVAILABLE');
      }
    },
  });
  return {
    readStatus: readStatus.timedOut
      ? { ...readStatus, timedOut: false, elapsed: 0 }
      : readStatus,
    hasCompletedPage: completedContext === context,
    pageFailure: failure?.scope === scopeKey ? failure.code : undefined,
  };
}
function usePPPoEJobPoll(p: SharedCtx) {
  const {
    job,
    context,
    statusRetry,
    profile,
    activation,
    device,
    lifeRef,
    primaryRef,
    valid,
  } = p;
  const latestRef = useLatestRef(p);
  useEffect(() => {
    const p = latestRef.current;

    if (!job) return;
    let stopped = false;
    const generation = lifeRef.current.generation;
    let timer: ReturnType<typeof setTimeout>;
    const poll = async () => {
      p.setStatusFailed(false);
      try {
        const r = await api.status(profile, activation, job);
        if (stopped || !valid(generation, r)) return;
        if (r.code !== 'OK') {
          p.setError(pppoeErrorMessage(r));
          p.setStatusFailed(true);
          return;
        }
        if (r.data?.job?.state === 'RUNNING') {
          timer = setTimeout(() => void poll(), 150);
        } else {
          pending.delete(context + '|collect|' + device.revision);
          p.setJob('');
          const code = r.data?.job?.code || 'SERVICE_UNAVAILABLE';
          p.setCollectionFailure(
            code === 'OK'
              ? undefined
              : { code, reason: equipmentMessage(code) },
          );
          p.setError(
            r.data?.job?.code === 'OK'
              ? ''
              : equipmentMessage(r.data?.job?.code || 'SERVICE_UNAVAILABLE'),
          );
          p.setCursor('');
          p.setHistory([]);
          p.bump((n) => n + 1);
          primaryRef.current?.focus();
        }
      } catch {
        if (!stopped) {
          p.setStatusFailed(true);
          p.setError(
            'Não foi possível consultar o estado. A atualização não será repetida automaticamente.',
          );
        }
      }
    };
    void poll();
    return () => {
      stopped = true;
      clearTimeout(timer);
    };
  }, [
    latestRef,
    job,
    context,
    statusRetry,
    profile,
    activation,
    device.revision,
    valid,
    lifeRef,
    primaryRef,
  ]);
}
function usePPPoEFocusAndSurface(p: SharedCtx) {
  const {
    exportFocusRef,
    detailIntentRef,
    lifeRef,
    csvExportControlRef,
    exportControlRef,
    detailHeadingRef,
    busy,
    selected,
    select,
    context,
    owner,
    tab,
    query,
    cursor,
  } = p;
  useLayoutEffect(() => {
    if (!busy && exportFocusRef.current) {
      const control =
        exportFocusRef.current === 'operational'
          ? csvExportControlRef
          : exportControlRef;
      exportFocusRef.current = '';
      control.current?.focus();
    }
  }, [busy, exportFocusRef, csvExportControlRef, exportControlRef]);
  useLayoutEffect(() => {
    if (selected) detailHeadingRef.current?.focus();
  }, [selected, detailHeadingRef]);
  const surface = [owner, tab, JSON.stringify(query), cursor].join('|');
  const [acceptedSurface, setAcceptedSurface] = useState(surface);
  if (acceptedSurface !== surface) {
    setAcceptedSurface(surface);
    select(undefined);
  }
  // A restarted collector drops its jobs, and no late answer would free them.
  const [acceptedContext, setAcceptedContext] = useState(context);
  if (acceptedContext !== context) {
    setAcceptedContext(context);
    p.setBusy(false);
    p.setJob('');
    p.setStatusFailed(false);
  }
  useLayoutEffect(() => {
    ++detailIntentRef.current;
  }, [surface, detailIntentRef]);
  useEffect(() => {
    const lifecycle = lifeRef.current;
    ++lifecycle.generation;
    return () => {
      ++lifecycle.generation;
    };
  }, [context, lifeRef]);
}
function retryableSessionDetail(code: string) {
  return (
    isTransientRead(code) ||
    code === 'OBSERVATION_UNAVAILABLE' ||
    code === 'CURSOR_INVALID'
  );
}

function usePPPoERunners(p: SharedCtx) {
  const { lifeRef, focusedControlRef, detailIntentRef, valid } = p;
  async function run(
    action: () => Promise<PPResult>,
    done?: (r: PPResult) => void,
  ) {
    const generation = lifeRef.current.generation;
    const trigger = focusedControlRef.current;
    p.setBusy(true);
    p.setError('');
    p.setNotice('');
    try {
      const r = await action();
      if (!valid(generation, r)) return;
      if (r.code !== 'OK') {
        p.setError(pppoeErrorMessage(r));
        if (
          [
            'JOB_INTERRUPTED',
            'REVISION_CONFLICT',
            'DEVICE_INACTIVE',
            'TRUST_REQUIRED',
          ].includes(r.code)
        )
          pending.delete(p.context + '|collect|' + p.device.revision);
      } else done?.(r);
    } catch {
      if (generation === lifeRef.current.generation)
        p.setError(
          'Resposta incerta. A ação mantém o mesmo identificador para reconciliação.',
        );
    } finally {
      if (generation === lifeRef.current.generation) {
        p.setBusy(false);
        trigger?.focus();
      }
    }
  }
  async function runDetail(
    action: (accept: () => boolean) => Promise<PPResult>,
    done: (r: PPResult) => void,
    current: () => boolean,
  ) {
    const generation = lifeRef.current.generation;
    const intent = ++detailIntentRef.current;
    const accept = () =>
      current() &&
      generation === lifeRef.current.generation &&
      intent === detailIntentRef.current;
    p.setError('');
    try {
      const r = await action(accept);
      if (!accept()) return;
      if (r.code === 'OBSERVATION_UNAVAILABLE') p.bump((n) => n + 1);
      if (retryableSessionDetail(r.code)) return 'retry';
      if (!valid(generation, r)) return;
      if (r.code !== 'OK') p.setError(pppoeErrorMessage(r));
      else done(r);
    } catch (error) {
      if (
        accept() &&
        error instanceof Error &&
        retryableSessionDetail(error.message)
      )
        return 'retry';
      if (accept())
        p.setError('Não foi possível carregar o detalhe. Tente novamente.');
    }
  }
  return { run, runDetail };
}
export function usePPPoEState(
  profile: string,
  activation: string,
  device: Device,
  refs: PPPoERefs,
  options: {
    initialTab: PPPoETab;
    doc?: Document;
    initialCurrent?: Promise<PPResult | undefined>;
    listVisible: boolean;
  },
) {
  const s = usePPPoEViewState(profile, activation, options.initialTab);
  const context = [profile, activation, device.id].join('|');
  // The open session belongs to the device: a collector restart keeps it.
  const owner = [profile, device.id].join('|');
  const valid = useCallback(
    (generation: number, r: PPResult) =>
      generation === refs.lifeRef.current.generation &&
      r.profile_id === profile &&
      r.activation_id === activation,
    [profile, activation, refs.lifeRef],
  );
  const ctx: SharedCtx = {
    ...s,
    ...refs,
    context,
    owner,
    profile,
    activation,
    device,
    valid,
    doc: options.doc,
  };
  const operationalSnapshot = useEquipmentSnapshot(
    profile,
    activation,
    device.id,
    device.revision,
    `${s.tab}|${s.selected?.row_id || ''}|${s.refresh}`,
  );
  const fastTrack = operationalSnapshot?.rows.find((r) => r.kind === 'resource')
    ?.health?.fasttrack_rules;
  usePPPoEFocusAndSurface(ctx);
  const initialRead = usePPPoEInitialLoad(
    ctx,
    options.initialCurrent,
    options.listVisible,
  );
  const pageRead = usePPPoEPageLoad(ctx, options.listVisible);
  useSavedSessions(ctx, options.listVisible);
  usePPPoEJobPoll(ctx);
  const { run, runDetail } = usePPPoERunners(ctx);
  function change(q: Partial<PPQuery>) {
    s.setQuery((v) => ({ ...v, ...q }));
    s.setCursor('');
    s.setHistory([]);
    s.select(undefined);
  }
  return {
    ...s,
    context,
    owner,
    doc: options.doc,
    profile,
    activation,
    device,
    fastTrack,
    initialRead,
    pageRead: pageRead.readStatus,
    pageFailure: pageRead.pageFailure,
    hasCompletedPage: pageRead.hasCompletedPage,
    run,
    runDetail,
    update: () => {
      s.setCollectionFailure(undefined);
      createUpdateHandler(ctx, run)();
    },
    change,
  };
}
