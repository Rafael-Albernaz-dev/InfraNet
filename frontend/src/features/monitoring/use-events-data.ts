import { useCallback, useEffect, useRef, useState } from 'react';
import type { RefObject } from 'react';
import {
  eventsAPI,
  type EventPeriod,
  type EventsQueryInput,
  type EventsResult,
} from '../../platform/wails/presentation';
import { EVENTS_PAGE_LIMIT } from './events-format';

const AUTO_REFRESH_MS = 10_000;

export type EventsDataInput = {
  profile: string;
  activation: string;
  connected: boolean;
  loaded: boolean;
  period: EventPeriod;
  deviceId: string;
  kind: string;
  source: string;
  offset: number;
  container: HTMLDivElement | null;
};

type StoredResponse = {
  scope: string;
  queryKey: string;
  result: EventsResult;
};

type QueryFields = Pick<
  EventsDataInput,
  'period' | 'deviceId' | 'kind' | 'source' | 'offset'
>;

function buildEventsQuery(p: QueryFields): EventsQueryInput {
  const input: EventsQueryInput = {
    period: p.period,
    limit: EVENTS_PAGE_LIMIT,
  };
  if (p.deviceId) input.device_id = p.deviceId;
  if (p.kind) input.kind = p.kind;
  if (p.source) input.source = p.source;
  if (p.offset > 0) input.offset = p.offset;
  return input;
}

function isMatchingScope(
  result: EventsResult,
  profile: string,
  activation: string,
): boolean {
  if (result.code !== 'OK') return true;
  return result.profile_id === profile && result.activation_id === activation;
}

function useEventsAutoRefresh(
  active: boolean,
  container: HTMLDivElement | null,
  trigger: () => void,
) {
  useEffect(() => {
    if (!active) return;
    const doc = container?.ownerDocument;
    const tick = () => {
      if (doc?.visibilityState === 'hidden') return;
      trigger();
    };
    const timer = setInterval(tick, AUTO_REFRESH_MS);
    const onVisibility = () => {
      if (doc?.visibilityState !== 'hidden') trigger();
    };
    doc?.addEventListener('visibilitychange', onVisibility);
    return () => {
      clearInterval(timer);
      doc?.removeEventListener('visibilitychange', onVisibility);
    };
  }, [active, container, trigger]);
}

type FetchRequest = QueryFields & {
  profile: string;
  activation: string;
  loaded: boolean;
  scope: string;
  queryKey: string;
  reload: number;
  inFlightRef: RefObject<boolean>;
  onResult: (entry: StoredResponse, valid: boolean) => void;
};

function useEventsFetch(r: FetchRequest) {
  const {
    profile,
    activation,
    loaded,
    scope,
    queryKey,
    reload,
    period,
    deviceId,
    kind,
    source,
    offset,
    inFlightRef,
    onResult,
  } = r;
  useEffect(() => {
    if (!loaded || !profile) return;
    let alive = true;
    inFlightRef.current = true;
    const query = buildEventsQuery({ period, deviceId, kind, source, offset });
    void eventsAPI
      .list(profile, activation, query)
      .then((result) => {
        if (!alive || !isMatchingScope(result, profile, activation)) return;
        const ok = result.code === 'OK' && Boolean(result.data);
        onResult({ scope, queryKey, result }, ok);
      })
      .catch(() => {
        if (!alive) return;
        const result: EventsResult = {
          code: 'SERVICE_UNAVAILABLE',
          profile_id: profile,
          activation_id: activation,
        };
        onResult({ scope, queryKey, result }, false);
      })
      .finally(() => {
        if (alive) inFlightRef.current = false;
      });
    return () => {
      alive = false;
      inFlightRef.current = false;
    };
  }, [
    scope,
    queryKey,
    reload,
    loaded,
    profile,
    activation,
    period,
    deviceId,
    kind,
    source,
    offset,
    inFlightRef,
    onResult,
  ]);
}

export function useEventsData(p: EventsDataInput) {
  const [reload, setReload] = useState(0);
  const [stored, setStored] = useState<StoredResponse>();
  const [lastValid, setLastValid] = useState<StoredResponse>();
  const inFlightRef = useRef(false);
  const scope = `${p.profile}|${p.activation}`;
  const queryKey = [
    scope,
    p.period,
    p.deviceId,
    p.kind,
    p.source,
    p.offset,
  ].join('|');
  const retry = useCallback(() => setReload((n) => n + 1), []);
  const backgroundTick = useCallback(() => {
    if (!inFlightRef.current) setReload((n) => n + 1);
  }, []);
  const onResult = useCallback((entry: StoredResponse, valid: boolean) => {
    setStored(entry);
    if (valid) setLastValid(entry);
  }, []);
  useEventsAutoRefresh(
    p.connected && p.loaded && Boolean(p.profile),
    p.container,
    backgroundTick,
  );
  useEventsFetch({
    profile: p.profile,
    activation: p.activation,
    loaded: p.loaded,
    period: p.period,
    deviceId: p.deviceId,
    kind: p.kind,
    source: p.source,
    offset: p.offset,
    scope,
    queryKey,
    reload,
    inFlightRef,
    onResult,
  });
  const current = stored?.queryKey === queryKey ? stored.result : undefined;
  const previous = lastValid?.scope === scope ? lastValid.result : undefined;
  return { current, previous, retry };
}
