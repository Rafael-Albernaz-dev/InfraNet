import { useState } from 'react';
import { useScreenRead } from '../../shared/hooks/use-screen-read';
import {
  eventsAPI,
  type EventPeriod,
  type EventSeverity,
  type EventsQueryInput,
  type EventsResult,
} from '../../platform/wails/presentation';
import { readCriticalOrOpen } from './priority-events';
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
  offset: number;
  priority?: EventSeverity[];
  openOnly?: boolean;
  criticalOrOpen?: boolean;
  container: HTMLDivElement | null;
};

type StoredResponse = {
  scope: string;
  queryKey: string;
  result: EventsResult;
};

type QueryFields = Pick<
  EventsDataInput,
  'period' | 'deviceId' | 'kind' | 'offset' | 'priority' | 'openOnly'
>;

function buildEventsQuery(p: QueryFields): EventsQueryInput {
  const input: EventsQueryInput = {
    period: p.period,
    limit: EVENTS_PAGE_LIMIT,
  };
  if (p.deviceId) input.device_id = p.deviceId;
  if (p.kind) input.kind = p.kind;
  if (p.priority?.length) input.priority = p.priority;
  if (p.openOnly) input.open_only = true;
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

export function useEventsData(p: EventsDataInput) {
  const [stored, setStored] = useState<StoredResponse>();
  const [lastValid, setLastValid] = useState<StoredResponse>();
  const scope = `${p.profile}|${p.activation}`;
  const queryKey = [
    scope,
    p.period,
    p.deviceId,
    p.kind,
    p.offset,
    p.priority?.join(','),
    p.openOnly,
    p.criticalOrOpen,
  ].join('|');
  const readStatus = useScreenRead({
    doc: p.container?.ownerDocument,
    enabled: p.loaded && Boolean(p.profile),
    scope: queryKey,
    cadence: p.connected ? AUTO_REFRESH_MS : 0,
    read: async (current) => {
      const { profile, activation } = p;
      const query = buildEventsQuery(p);
      const result = await (
        p.criticalOrOpen
          ? readCriticalOrOpen(profile, activation, query, current)
          : eventsAPI.list(profile, activation, query)
      ).catch((): EventsResult => ({
        code: 'SERVICE_UNAVAILABLE',
        profile_id: profile,
        activation_id: activation,
      }));
      if (!current() || !isMatchingScope(result, profile, activation)) return;
      const entry = { scope, queryKey, result };
      setStored(entry);
      if (result.code === 'OK' && result.data) setLastValid(entry);
    },
  });
  const current = stored?.queryKey === queryKey ? stored.result : undefined;
  const previous = lastValid?.scope === scope ? lastValid.result : undefined;
  return { current, previous, retry: readStatus.retry, readStatus };
}
