import { useCallback, useEffect, useRef, useState } from 'react';
import {
  pppCatalogAPI,
  type PPPQuery,
  type PPPScreen,
} from '../../platform/wails/presentation';
import type { PPResult } from '../../platform/wails/pppoe-types';
import { useLocalTablePreference } from '../../shared/ui/use-local-table-preference';
import { shareInFlight } from '../../shared/in-flight';
import { pppColumns } from './ppp-columns';
export type PPPTableInput = {
  profile: string;
  activation: string;
  screen: PPPScreen;
  device?: string;
  refresh?: number;
  active?: boolean;
};
type PPPTarget = {
  profile: string;
  activation: string;
  device?: string;
  body: string;
};
type PPPResponse = { scope: string; queryKey: string; result: PPResult };
const sharePage = shareInFlight<PPResult>();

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
  const readNow = useRef<() => void>(undefined);
  const cursorsRef = useRef<{ context: string; map: Record<number, string> }>({
    context: '',
    map: { 1: '' },
  });
  const { profile, activation, device, body } = target;
  const { screen } = JSON.parse(body) as PPPQuery;
  const scope = JSON.stringify([profile, activation, device, screen]);
  const cursorContext = JSON.stringify([scope, body]);
  const queryKey = JSON.stringify([cursorContext, page]);
  useEffect(() => {
    if (!active || !doc) return;
    if (cursorsRef.current.context !== cursorContext) {
      cursorsRef.current = { context: cursorContext, map: { 1: '' } };
    }
    let alive = true;
    let pending = false;
    const read = async () => {
      if (!alive || pending || doc.hidden) return;
      pending = true;
      try {
        const result = await fetchPPPPage(
          { profile, activation, device, body },
          page,
          cursorsRef.current.map,
          () => alive && !doc.hidden,
        );
        if (
          !alive ||
          !result ||
          result.profile_id !== profile ||
          result.activation_id !== activation
        )
          return;
        const next = { scope, queryKey, result };
        setResponse((old) => retainPPPResponse(old, next));
        if (result.code === 'OK')
          savePrevious((old) => retainPPPResponse(old, next));
      } catch {
        if (alive && !doc.hidden)
          setResponse({
            scope,
            queryKey,
            result: {
              code: 'UNAVAILABLE',
              profile_id: profile,
              activation_id: activation,
            },
          });
      } finally {
        pending = false;
      }
    };
    const run = () => void read();
    readNow.current = run;
    run();
    const timer = setInterval(run, screen === 'sessions' ? 5000 : 10_000);
    doc.defaultView?.addEventListener('focus', run);
    doc.addEventListener('visibilitychange', run);
    return () => {
      alive = false;
      readNow.current = undefined;
      clearInterval(timer);
      doc.defaultView?.removeEventListener('focus', run);
      doc.removeEventListener('visibilitychange', run);
    };
  }, [
    active,
    activation,
    body,
    cursorContext,
    device,
    doc,
    page,
    profile,
    queryKey,
    refresh,
    scope,
    screen,
  ]);
  const retry = useCallback(() => readNow.current?.(), []);
  return {
    retry,
    result: response?.queryKey === queryKey ? response.result : undefined,
    previous: previous?.scope === scope ? previous.result : undefined,
  };
}

function retainPPPResponse(old: PPPResponse | undefined, next: PPPResponse) {
  return old?.queryKey === next.queryKey &&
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
  );
  const [page, setPage] = useState(1);
  const state = preference.state;
  const body = JSON.stringify({
    screen: p.screen,
    search: state.search,
    filters: state.filters,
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
    result: out.result,
    previous: out.previous,
    service: {
      total: (out.result?.data ?? out.previous?.data)?.total ?? 0,
      page,
      busy: !out.result,
      onPage: setPage,
      change: () => setPage(1),
    },
  };
}
