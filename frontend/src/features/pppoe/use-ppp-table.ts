import { useCallback, useEffect, useRef, useState } from 'react';
import {
  pppCatalogAPI,
  type PPPQuery,
  type PPPScreen,
} from '../../platform/wails/presentation';
import type { PPResult } from '../../platform/wails/pppoe-types';
import { useTablePreference } from '../../shared/ui/table-preferences';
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

async function fetchCachedPPPPage(
  target: PPPTarget,
  page: number,
  cursors: Record<number, string>,
  alive: () => boolean,
): Promise<PPResult | undefined> {
  const result = await pppCatalogAPI.list(
    target.profile,
    target.activation,
    target.device || '',
    JSON.parse(target.body) as PPPQuery,
    cursors[page],
  );
  if (!alive()) return undefined;
  if (result.code === 'OK' && result.data?.next_cursor) {
    cursors[page + 1] = result.data.next_cursor;
  } else if (result.code === 'OK') {
    delete cursors[page + 1];
  }
  return result;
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
  const query = JSON.parse(target.body) as PPPQuery;
  let cursor = '';
  let result: PPResult | undefined;
  for (let i = 1; i <= page; i++) {
    cursors[i] = cursor;
    result = await pppCatalogAPI.list(
      target.profile,
      target.activation,
      target.device || '',
      query,
      cursor,
    );
    if (!alive()) return undefined;
    const next = result.code === 'OK' ? result.data?.next_cursor : undefined;
    if (next) cursors[i + 1] = next;
    if (!next || i === page) break;
    cursor = next;
  }
  return result;
}

function usePPPAutoReload(
  screen: PPPScreen,
  active: boolean | undefined,
  bump: () => void,
) {
  useEffect(() => {
    if (screen !== 'sessions' || active === false) return;
    const timer = setInterval(bump, 5000);
    return () => clearInterval(timer);
  }, [screen, active, bump]);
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

function pppTableResponse(
  p: PPPTableInput,
  queryKey: string,
  response?: { queryKey: string; result: PPResult },
) {
  const result = response?.queryKey === queryKey ? response.result : undefined;
  const valid =
    result?.profile_id === p.profile && result.activation_id === p.activation;
  const current = valid ? result : undefined;
  return {
    result: current,
    previous: response?.result,
    total: (current ?? response?.result)?.data?.total || 0,
  };
}

export function usePPPTable(p: PPPTableInput) {
  const columns = pppColumns(p.screen, !p.device);
  const preference = useTablePreference(
    'ppp-' + p.screen + (p.device ? '-device' : '-all'),
    defaultPPPPreference(columns),
  );
  const [page, setPage] = useState(1);
  const [reload, bump] = useState(0);
  const [response, setResponse] = useState<{
    queryKey: string;
    result: PPResult;
  }>();
  const cursorsRef = useRef<{ context: string; map: Record<number, string> }>({
    context: '',
    map: { 1: '' },
  });
  const triggerBump = useCallback(() => bump((n) => n + 1), []);
  usePPPAutoReload(p.screen, p.active, triggerBump);
  const state = preference.state;
  const body = JSON.stringify({
    screen: p.screen,
    search: state.search,
    filters: state.filters,
    sort: state.sort?.column || '',
    desc: !!state.sort?.desc,
    page_size: state.page_size,
  } satisfies PPPQuery);
  const cursorContext = [p.profile, p.activation, p.device, body].join('|');
  const queryKey = [cursorContext, page].join('|');
  useEffect(() => {
    if (!preference.loaded) return;
    if (cursorsRef.current.context !== cursorContext) {
      cursorsRef.current = { context: cursorContext, map: { 1: '' } };
    }
    let alive = true;
    const target = {
      profile: p.profile,
      activation: p.activation,
      device: p.device,
      body,
    };
    void fetchPPPPage(target, page, cursorsRef.current.map, () => alive)
      .then((result) => {
        if (alive && result) setResponse({ queryKey, result });
      })
      .catch(() => {
        if (alive)
          setResponse({
            queryKey,
            result: {
              code: 'UNAVAILABLE',
              profile_id: p.profile,
              activation_id: p.activation,
            },
          });
      });
    return () => {
      alive = false;
    };
  }, [
    queryKey,
    cursorContext,
    body,
    page,
    reload,
    p.refresh,
    p.profile,
    p.activation,
    p.device,
    preference.loaded,
  ]);
  const out = pppTableResponse(p, queryKey, response);
  return {
    columns,
    preference,
    page,
    setPage,
    retry: triggerBump,
    result: out.result,
    previous: out.previous,
    service: {
      total: out.total,
      page,
      busy: !out.result,
      onPage: setPage,
      change: () => setPage(1),
    },
  };
}
