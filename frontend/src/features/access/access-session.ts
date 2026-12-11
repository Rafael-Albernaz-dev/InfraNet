import { useSessionView } from './use-session-view';
import { useCallback, useEffect, useRef, useState } from 'react';
import { useSessionRefs } from './access-session-refs';
import { observeVisibleDocument } from '../../shared/observe-visible-document';
import { useLatestRef } from '../../shared/hooks/use-latest-ref';
import type { Page } from './desktop-model';
import type { Branding } from './desktop-model';
import { acceptEquipmentAuthority } from './equipment-receipts';
import type { Intent } from './microcopy';
import { message } from './microcopy';
import type { Result } from '../../platform/wails/presentation';
import { access } from '../../platform/wails/presentation';

const CONNECTION_EXPIRY_MS = 8000;

export const initial: Result = {
  code: 'SERVICE_UNAVAILABLE',
  request_id: '',
  instance_id: '',
  activation_id: '',
  profile_id: '',
  heartbeat: 0,
  setup: false,
  authenticated: false,
  name: '',
  theme: 'light',
  recovery: '',
  companies: [],
};

export function useBrandState(view: Result, connected: boolean) {
  const [brandState, setBrandState] = useState<{
    key: string;
    value: Branding;
  }>({ key: '', value: { name: '', logo: '', accent: 'teal' } });
  const brandRead = useRef(0);
  const [brandRetry, retryBrand] = useState(0);
  const [brandError, setBrandError] = useState('');
  const brandKey = [
    view.instance_id,
    view.profile_id,
    view.activation_id,
    view.authenticated,
  ].join('|');
  useEffect(() => {
    let cancelled = false;
    const read = ++brandRead.current;
    if (!view.authenticated || !view.profile_id || !connected) return;
    void access
      .getBrand(view.profile_id, view.activation_id)
      .then((r) => {
        if (cancelled || read !== brandRead.current) return;
        if (r.code === 'OK' && r.brand) {
          setBrandState({ key: brandKey, value: r.brand });
          setBrandError('');
        } else setBrandError(message(r.code, 'brand'));
      })
      .catch(() => {
        if (!cancelled && read === brandRead.current)
          setBrandError(message('SERVICE_UNAVAILABLE', 'brand'));
      });
    return () => {
      cancelled = true;
    };
  }, [
    brandKey,
    view.authenticated,
    view.profile_id,
    view.activation_id,
    connected,
    brandRetry,
  ]);
  const savedBrand =
    brandState.key === brandKey
      ? brandState.value
      : { name: '', logo: '', accent: 'teal' };
  return {
    brandKey,
    brandState,
    setBrandState,
    brandRead,
    brandError,
    setBrandError,
    retryBrand,
    savedBrand,
  };
}

type StatusPollRefs = {
  working: React.RefObject<boolean>;
  epoch: React.RefObject<number>;
};

function trackCollectorContact(
  { working, epoch }: StatusPollRefs,
  setConnected: (value: boolean) => void,
) {
  let deadline: ReturnType<typeof setTimeout>;
  let contactEpoch: number | undefined;
  const renew = () => {
    const generation = epoch.current;
    clearTimeout(deadline);
    deadline = setTimeout(() => {
      if (generation === epoch.current && !working.current) setConnected(false);
    }, CONNECTION_EXPIRY_MS);
  };
  return {
    // The collector's independent relay can confirm contact while account calls wait.
    pulse: () => {
      if (working.current) return;
      contactEpoch = epoch.current;
      setConnected(true);
      renew();
    },
    hasPulse: () => contactEpoch === epoch.current,
    renew,
    stop: () => clearTimeout(deadline),
  };
}

function startStatusPoll(
  { working, epoch }: StatusPollRefs,
  accept: (r: Result) => void,
  setConnected: (v: boolean) => void,
  collector: ReturnType<typeof trackCollectorContact>,
) {
  let stopped = false;
  let timer: ReturnType<typeof setTimeout>;
  let responseDeadline: ReturnType<typeof setTimeout>;
  let failures = 0;
  let pending = false;
  let failureEpoch = epoch.current;
  const recordFailure = () => {
    failures++;
    if (failures === 2 && !collector.hasPulse()) setConnected(false);
  };
  const request = async () => {
    const generation = epoch.current;
    if (failureEpoch !== generation) {
      failureEpoch = generation;
      failures = 0;
    }
    if (working.current) return;
    const current = () => !stopped && generation === epoch.current;
    // The native call can wait for the collector queue before its IPC budget starts.
    responseDeadline = setTimeout(() => {
      if (current() && !collector.hasPulse()) setConnected(false);
    }, CONNECTION_EXPIRY_MS);
    try {
      const r = await access.status();
      if (!current()) return;
      if (r.code === 'OK' || r.code === 'UNAUTHENTICATED') {
        failures = 0;
        accept(r);
        if (r.code === 'OK' && collector.hasPulse()) collector.renew();
      } else recordFailure();
    } catch {
      if (current()) recordFailure();
    } finally {
      clearTimeout(responseDeadline);
    }
  };
  const poll = async () => {
    pending = true;
    await request();
    pending = false;
    if (!stopped)
      timer = setTimeout(() => void poll(), 1000 * 2 ** Math.min(failures, 2));
  };
  void poll();
  return {
    // The collector answers again: do not sit out the delay left by the failures.
    wake: () => {
      if (stopped || pending || !failures) return;
      clearTimeout(timer);
      void poll();
    },
    stop: () => {
      stopped = true;
      clearTimeout(timer);
      clearTimeout(responseDeadline);
    },
  };
}

export function useStatusPoll(
  { working, epoch }: StatusPollRefs,
  accept: (r: Result) => void,
  setConnected: (v: boolean) => void,
  invalidate: () => void,
  doc: Document | undefined,
) {
  const collectorPulseRef = useRef<() => void>(() => {});
  useEffect(() => {
    if (!doc) return;
    const stop = observeVisibleDocument(doc, () => {
      const refs = { working, epoch };
      const collector = trackCollectorContact(refs, setConnected);
      const status = startStatusPoll(refs, accept, setConnected, collector);
      collectorPulseRef.current = () => {
        collector.pulse();
        status.wake();
      };
      return () => {
        collectorPulseRef.current = () => {};
        collector.stop();
        status.stop();
      };
    });
    return () => {
      stop();
      invalidate();
    };
  }, [accept, doc, epoch, invalidate, setConnected, working]);
  return useCallback(() => collectorPulseRef.current(), []);
}

export type PerformFn = (
  call: () => Promise<Result>,
  after?: (r: Result) => void,
  applyResult?: boolean,
  intent?: Intent,
) => Promise<boolean>;

export function syncAuthority(r: Result) {
  if (r.code === 'UNAUTHENTICATED') acceptEquipmentAuthority('', '');
  else if (r.code === 'OK')
    acceptEquipmentAuthority(
      r.authenticated ? r.profile_id : '',
      r.authenticated ? r.activation_id : '',
    );
}

export function hasScopeChanged(previous: Result, r: Result): boolean {
  const reconnected = previous.instance_id !== r.instance_id;
  return (
    previous.authenticated !== r.authenticated ||
    previous.profile_id !== r.profile_id ||
    previous.name !== r.name ||
    (!reconnected && previous.activation_id !== r.activation_id)
  );
}

export type SessionRefs = {
  securityLockedRef: React.MutableRefObject<boolean>;
  epochRef: React.MutableRefObject<number>;
  hadAuthRef: React.MutableRefObject<boolean>;
  contextKeyRef: React.MutableRefObject<string>;
  surfaceRef: React.MutableRefObject<number>;
  previousViewRef: React.MutableRefObject<Result>;
  setError: (v: string) => void;
  setRecovery: (v: string) => void;
  setDialog: (v: string) => void;
  setRecoveryUncertain: (v: boolean) => void;
  setView: (v: Result) => void;
  setNavigationActivation: (activation: string) => void;
  setConnected: (v: boolean) => void;
};

export function applySessionResult(
  r: Result,
  refs: SessionRefs,
  setPage: (p: Page) => void,
  setTheme: (t: string) => void,
) {
  syncAuthority(r);
  const key = [
    r.instance_id,
    r.authenticated,
    r.profile_id,
    r.activation_id,
    r.name,
  ].join('|');
  const previous = refs.previousViewRef.current;
  if (refs.contextKeyRef.current && refs.contextKeyRef.current !== key)
    refs.epochRef.current++;
  if (hasScopeChanged(previous, r)) {
    refs.setNavigationActivation(r.authenticated ? r.activation_id : '');
    refs.setError('');
    refs.surfaceRef.current++;
    if (!r.authenticated && previous.authenticated) {
      refs.securityLockedRef.current = false;
      refs.setRecoveryUncertain(false);
      refs.setRecovery('');
    }
    if (!refs.securityLockedRef.current) {
      refs.setDialog('');
      if (previous.authenticated || r.authenticated) refs.setRecovery('');
    }
  }
  refs.previousViewRef.current = r;
  refs.contextKeyRef.current = key;
  refs.setView({ ...r, recovery: '' });
  refs.setConnected(r.code === 'OK');
  if (r.authenticated) {
    setTheme(r.theme);
    if (!refs.hadAuthRef.current)
      setPage(r.open_company ? 'overview' : 'companies');
  }
  refs.hadAuthRef.current = r.authenticated;
}

export function useAccessSession(
  setPage: (p: Page) => void,
  setTheme: (t: string) => void,
  doc: Document | undefined,
) {
  const state = useSessionView(initial);
  const refs = useSessionRefs(initial),
    stateRef = useLatestRef(state);
  const { securityLockedRef, epochRef, workingRef, surfaceRef } = refs;
  const { setConnected } = state;
  const bumpSurface = useCallback(() => {
    surfaceRef.current++;
  }, [surfaceRef]);
  const accept = useCallback(
    (r: Result) =>
      applySessionResult(
        r,
        { ...refs, ...stateRef.current },
        setPage,
        setTheme,
      ),
    [refs, stateRef, setPage, setTheme],
  );
  const invalidate = useCallback(() => {
    epochRef.current++;
  }, [epochRef]);
  const collectorPulse = useStatusPoll(
    { working: workingRef, epoch: epochRef },
    accept,
    setConnected,
    invalidate,
    doc,
  );
  const acceptCollectorPulse = useCallback(() => {
    if (refs.previousViewRef.current.authenticated) collectorPulse();
  }, [collectorPulse, refs]);
  return {
    ...state,
    securityLockedRef,
    epochRef,
    workingRef,
    surfaceRef,
    bumpSurface,
    accept,
    acceptCollectorPulse,
    invalidate,
  };
}

export function createBrandSaver(
  view: Result,
  brand: ReturnType<typeof useBrandState>,
  perform: PerformFn,
) {
  if (!view.profile_id || brand.brandState.key !== brand.brandKey)
    return undefined;
  return async (nextBrand: Branding) => {
    ++brand.brandRead.current;
    const expected = brand.brandKey;
    let success = false;
    let committed = false;
    await perform(
      async () => {
        const result = await access.saveBrand(
          view.profile_id,
          view.activation_id,
          nextBrand,
        );
        committed = result.code === 'OK';
        return result;
      },
      (r) => {
        if (r.brand && expected === brand.brandKey) {
          brand.setBrandState({ key: expected, value: r.brand });
          brand.setBrandError('');
          success = true;
        }
      },
      false,
      'brand',
    );
    if (committed && !success) brand.retryBrand((n) => n + 1);
    return success;
  };
}
