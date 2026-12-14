import { savedReadFailed } from './saved-ppp-read';
import { signalColumns } from '../equipment/ap-station-signal-label';
import { useRef, useState } from 'react';
import {
  SCREEN_READ_DEADLINE_MS,
  useScreenRead,
} from '../../shared/hooks/use-screen-read';
import {
  pppCatalogAPI,
  type PPPQuery,
  type PPPScreen,
} from '../../platform/wails/presentation';
import type { PPResult } from '../../platform/wails/pppoe-types';
import { useLocalTablePreference } from '../../shared/ui/use-local-table-preference';
import { shareInFlight } from '../../shared/in-flight';
import { isTransientRead } from '../../shared/read-retry';
import { pppColumns } from './ppp-columns';
export type PPPTableInput = {
  profile: string;
  activation: string;
  screen: PPPScreen;
  device?: string;
  refresh?: number;
  active?: boolean;
  onlyOnline?: boolean;
};
type PPPTarget = {
  profile: string;
  activation: string;
  device?: string;
  body: string;
};
type PPPResponse = {
  scope: string;
  queryKey: string;
  result: PPResult;
  failures: number;
};
const sharePage = shareInFlight<PPResult>(SCREEN_READ_DEADLINE_MS);

function listPage(target: PPPTarget, cursor: string) {
  const { profile, activation, device = '', body } = target;
  const key = JSON.stringify([profile, activation, device, body, cursor]);
  return sharePage(key, () =>
    pppCatalogAPI.list(
      profile,
      activation,
      device,
      JSON.parse(body) as PPPQuery,
      cursor,
    ),
  );
}

async function fetchCachedPPPPage(
  target: PPPTarget,
  page: number,
  cursors: Record<number, string>,
  alive: () => boolean,
): Promise<PPResult | undefined> {
  const result = await listPage(target, cursors[page]);
  if (!alive() || !belongsTo(target, result)) return undefined;
  if (result.code === 'OK' && result.data?.next_cursor) {
    cursors[page + 1] = result.data.next_cursor;
  } else if (result.code === 'OK') {
    delete cursors[page + 1];
  }
  return result;
}

function belongsTo(target: PPPTarget, result: PPResult) {
  return (
    result.profile_id === target.profile &&
    result.activation_id === target.activation
  );
}

async function fetchPPPPage(
  target: PPPTarget,
  page: number,
  cursors: Record<number, string>,
  alive: () => boolean,
): Promise<PPResult | undefined> {
  if (cursors[page] !== undefined) {
    return fetchCachedPPPPage(target, page, cursors, alive);
  }
  let cursor = '';
  let result: PPResult | undefined;
  for (let i = 1; i <= page; i++) {
    cursors[i] = cursor;
    result = await listPage(target, cursor);
    if (!alive() || !belongsTo(target, result)) return undefined;
    const next = result.code === 'OK' ? result.data?.next_cursor : undefined;
    if (next) cursors[i + 1] = next;
    if (!next || i === page) break;
    cursor = next;
  }
  return result;
}

function defaultPPPPreference(columns: ReturnType<typeof pppColumns>) {
  return {
    columns: columns
      .slice(1)
      .filter((c) => !c.optional)
      .map((c) => c.id),
    search: '',
    filters: {},
    sort: null,
    manual: [],
    page_size: 50,
  };
}

function usePPPPage(
  target: PPPTarget,
  page: number,
  active: boolean,
  doc: Document | null,
  refresh?: number,
) {
  const [response, setResponse] = useState<PPPResponse>();
  const [previous, savePrevious] = useState<PPPResponse>();
  const cursorsRef = useRef<{ context: string; map: Record<number, string> }>({
    context: '',
    map: { 1: '' },
  });
  const { profile, activation, device, body } = target;
  const { screen } = JSON.parse(body) as PPPQuery;
  const scope = JSON.stringify([profile, device, screen]);
  const cursorContext = JSON.stringify([scope, activation, body]);
  const queryKey = JSON.stringify([cursorContext, page]);
  const publish = (result: PPResult) => {
    const next = { scope, queryKey, result, failures: 0 };
    setResponse((old) => updatePPPResponse(old, next));
    if (result.code === 'OK')
      savePrevious((old) => updatePPPResponse(old, next));
  };
  const fail = (code: string) =>
    publish({ code, profile_id: profile, activation_id: activation });
  const readStatus = useScreenRead({
    doc: doc ?? undefined,
    enabled: active,
    scope: JSON.stringify([queryKey, refresh]),
    cadence: screen === 'sessions' ? 5000 : 10_000,
    keepFreshOnResume: true,
    onFocus: true,
    onTimeout: () => fail('DEADLINE_EXCEEDED'),
    read: async (current) => {
      if (cursorsRef.current.context !== cursorContext) {
        cursorsRef.current = { context: cursorContext, map: { 1: '' } };
      }
      try {
        const result = await fetchPPPPage(
          target,
          page,
          cursorsRef.current.map,
          current,
        );
        if (!current() || !result) return;
        if (isTransientRead(result.code)) return 'retry';
        publish(result);
      } catch {
        if (current()) fail('UNAVAILABLE');
      }
    },
  });
  const latest = response?.queryKey === queryKey ? response : undefined;
  const saved = previous?.scope === scope ? previous.result : undefined;
  return {
    retry: readStatus.retry,
    readStatus: {
      ...readStatus,
      timedOut: false,
      elapsed: readStatus.timedOut ? 0 : readStatus.elapsed,
    },
    result: latest?.result,
    previous: saved,
    failed: savedReadFailed(latest?.failures ?? 0, Boolean(saved?.data)),
  };
}

function updatePPPResponse(old: PPPResponse | undefined, next: PPPResponse) {
  if (next.result.code !== 'OK')
    return {
      ...next,
      failures: (old?.queryKey === next.queryKey ? old.failures : 0) + 1,
    };
  return old?.queryKey === next.queryKey &&
    old.failures === 0 &&
    JSON.stringify(old.result) === JSON.stringify(next.result)
    ? old
    : next;
}

export function usePPPTable(p: PPPTableInput, doc: Document | null) {
  const columns = pppColumns(p.screen, !p.device);
  const preference = useLocalTablePreference(
    p.profile,
    'ppp-' + p.screen + (p.device ? '-device' : '-all'),
    defaultPPPPreference(columns),
    p.screen === 'sessions' ? signalColumns : undefined,
  );
  const [page, setPage] = useState(1);
  const state = preference.state;
  const body = JSON.stringify({
    screen: p.screen,
    search: state.search,
    filters: p.onlyOnline
      ? { ...state.filters, state: 'ONLINE' }
      : state.filters,
    sort: state.sort?.column || '',
    desc: !!state.sort?.desc,
    page_size: state.page_size,
  } satisfies PPPQuery);
  const out = usePPPPage(
    { profile: p.profile, activation: p.activation, device: p.device, body },
    page,
    p.active !== false,
    doc,
    p.refresh,
  );
  return {
    columns,
    preference,
    page,
    setPage,
    retry: out.retry,
    readStatus: out.readStatus,
    result: out.result,
    previous: out.previous,
    failed: out.failed,
    service: {
      total: (out.result?.data ?? out.previous?.data)?.total ?? 0,
      page,
      busy: !out.result,
      onPage: setPage,
      change: () => setPage(1),
    },
  };
}
