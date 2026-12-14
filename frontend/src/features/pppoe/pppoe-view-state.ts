import type { SessionDetailTab } from '../../shared/session-detail-tabs';
import { signalColumns } from '../equipment/ap-station-signal-label';
import { SESSION_DEFAULT_COLUMNS, sessionQuery } from './session-table-control';
import { useLocalTablePreference } from '../../shared/ui/use-local-table-preference';
import { useLayoutEffect, useState } from 'react';
import { acceptEquipmentAuthority } from '../access/equipment-receipts';
import { FRESH_QUERY } from './pppoe-context-actions';
import type { HistoryPeriod } from './ppp-history-panel';
import type { PPResult, PPRow } from '../../platform/wails/presentation';
import type { PPObservation } from '../../platform/wails/pppoe-types';
export type PPPoETab =
  | 'servers'
  | 'secrets'
  | 'profiles'
  | 'l2tp'
  | 'sessions'
  | 'history'
  | 'catalog'
  | 'radius'
  | 'monitoring';
function usePPPoEPageStatus() {
  const [pageState, setPageState] = useState<
    'idle' | 'loading' | 'ready' | 'error'
  >('loading');
  const [statusFailed, setStatusFailed] = useState(false);
  const [statusRetry, retryStatus] = useState(0);
  const [detailTab, setDetailTab] = useState<SessionDetailTab>('information');
  const [initialFailed, setInitialFailed] = useState(false);
  const [current, setCurrent] = useState<PPObservation>();
  const [blockedCount, setBlockedCount] = useState<number>();
  const [historyPeriod, setHistoryPeriod] = useState<HistoryPeriod>('today');
  return {
    pageState,
    setPageState,
    statusFailed,
    setStatusFailed,
    statusRetry,
    retryStatus,
    detailTab,
    setDetailTab,
    initialFailed,
    setInitialFailed,
    current,
    setCurrent,
    blockedCount,
    setBlockedCount,
    historyPeriod,
    setHistoryPeriod,
  };
}
function usePPPoEListState(profile: string) {
  const tablePreference = useLocalTablePreference(
    profile,
    'sessions',
    {
      columns: SESSION_DEFAULT_COLUMNS,
      filters: {},
      search: '',
      sort: null,
      manual: [],
      page_size: 50,
    },
    signalColumns,
  );
  const [options, setOptions] = useState<Record<string, string[]>>({});
  const [rows, setRows] = useState<PPRow[]>([]);
  const [query, setQuery] = useState(() => ({
    ...FRESH_QUERY(),
    ...sessionQuery(tablePreference.state),
  }));
  const [cursor, setCursor] = useState('');
  const [next, setNext] = useState('');
  const [history, setHistory] = useState<string[]>([]);
  return {
    rows,
    tablePreference,
    setRows,
    options,
    setOptions,
    query,
    setQuery,
    cursor,
    setCursor,
    next,
    setNext,
    history,
    setHistory,
  };
}
function usePPPoESelectionState(initialTab: PPPoETab) {
  const [selected, select] = useState<PPRow>();
  const [tab, setTab] = useState<PPPoETab>(initialTab);
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');
  const [collectionFailure, setCollectionFailure] = useState<{
    code: string;
    reason: string;
  }>();
  const [lastAttempt, setLastAttempt] =
    useState<NonNullable<PPResult['data']>['attempt']>();
  const [attempt, setAttempt] = useState('');
  return {
    selected,
    select,
    tab,
    setTab,
    error,
    setError,
    notice,
    setNotice,
    collectionFailure,
    setCollectionFailure,
    lastAttempt,
    setLastAttempt,
    attempt,
    setAttempt,
  };
}
function usePPPoEJobState() {
  const [job, setJob] = useState('');
  const [busy, setBusy] = useState(false);
  const [loading, setLoading] = useState(true);
  const [total, setTotal] = useState(0);
  const [refresh, bump] = useState(0);
  return {
    job,
    setJob,
    busy,
    setBusy,
    loading,
    setLoading,
    total,
    setTotal,
    refresh,
    bump,
  };
}

export function usePPPoEViewState(
  profile: string,
  activation: string,
  initialTab: PPPoETab,
) {
  useLayoutEffect(() => {
    acceptEquipmentAuthority(profile, activation);
  }, [profile, activation]);
  return {
    ...usePPPoEPageStatus(),
    ...usePPPoEListState(profile),
    ...usePPPoESelectionState(initialTab),
    ...usePPPoEJobState(),
  };
}
