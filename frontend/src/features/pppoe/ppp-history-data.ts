import { useEffect, useRef, useState } from 'react';
import {
  pppCatalogAPI,
  pppoeAPI,
  type PPResult,
  type PPSessionHistory,
} from '../../platform/wails/presentation';
import { useLatestRef } from '../../shared/hooks/use-latest-ref';
import { compareTableValues } from '../../shared/ui/table-model';
import type { Device } from '../equipment/equipment-api';
import { formatDate, formatDuration } from '../equipment/network-format';

export type HistoryPeriod = 'today' | '24h' | '7d' | '30d';

export const HISTORY_PERIODS: readonly {
  id: HistoryPeriod;
  label: string;
}[] = [
  { id: 'today', label: 'Hoje' },
  { id: '24h', label: 'Últimas 24 h' },
  { id: '7d', label: '7 dias' },
  { id: '30d', label: '30 dias' },
];

export const HISTORY_ABSENT = 'Não informado nesta leitura';

export type HistoryData = {
  key: string;
  rows: PPSessionHistory[];
  next: string;
  total: number;
  dropsToday?: number;
  at?: string;
  error?: string;
};

export function historyColumns(allDevices: boolean) {
  const cols = [
    { id: 'disconnected_at', label: 'Caiu em', optional: false },
    { id: 'login', label: 'Login PPPoE', optional: false },
    { id: 'client', label: 'Cliente', optional: false },
    { id: 'outage', label: 'Ficou fora', optional: false },
    { id: 'reason', label: 'Motivo', optional: false },
  ];
  if (allDevices)
    cols.push({ id: 'concentrator', label: 'Concentrador', optional: false });
  cols.push(
    { id: 'service', label: 'Serviço', optional: true },
    { id: 'caller_id', label: 'Caller ID', optional: true },
  );
  return cols;
}

export function historyCellValue(
  row: PPSessionHistory,
  col: string,
  deviceNames: Map<string, string>,
): string {
  const getters: Record<string, () => string | undefined> = {
    disconnected_at: () =>
      row.disconnected_at ? formatDate(row.disconnected_at) : undefined,
    login: () => row.row?.login || row.login,
    client: () => row.row?.client,
    outage: () => {
      if (row.outage_seconds !== undefined)
        return formatDuration(row.outage_seconds);
      if (row.still_out) return 'Ainda fora';
      return undefined;
    },
    reason: () => row.reason,
    concentrator: () => deviceNames.get(row.device_id) || row.device_id,
    service: () => row.row?.context?.service,
    caller_id: () => row.row?.caller_id,
  };
  return getters[col]?.() || HISTORY_ABSENT;
}

export function filterAndSortHistoryRows(
  rows: PPSessionHistory[],
  search: string,
  sort: { column: string; desc: boolean } | null,
  cols: { id: string }[],
  deviceNames: Map<string, string>,
) {
  const term = search.trim().toLocaleLowerCase('pt-BR');
  const filtered = term
    ? rows.filter((r) =>
        cols.some((c) =>
          historyCellValue(r, c.id, deviceNames)
            .toLocaleLowerCase('pt-BR')
            .includes(term),
        ),
      )
    : rows;
  if (!sort) return filtered;
  return [...filtered].sort((a, b) =>
    compareTableValues(
      sort.column === 'disconnected_at'
        ? a.disconnected_at
        : historyCellValue(a, sort.column, deviceNames),
      sort.column === 'disconnected_at'
        ? b.disconnected_at
        : historyCellValue(b, sort.column, deviceNames),
      sort.desc,
    ),
  );
}

export function historyFilters(
  rows: PPSessionHistory[],
  devices: Device[] | undefined,
  allDevices: boolean,
) {
  const reasons = Array.from(
    new Set(rows.map((r) => r.reason).filter(Boolean)),
  ).map((value) => ({ value, label: value }));
  const filters = [{ id: 'reason', label: 'Motivo', options: reasons }];
  if (allDevices) {
    filters.push({
      id: 'concentrator',
      label: 'Concentrador',
      options: (devices || []).map((d) => ({ value: d.name, label: d.name })),
    });
  }
  return filters;
}

function readDropsToday(sum?: PPResult): number | undefined {
  return sum?.code === 'OK' ? sum.data?.summary?.drops_today : undefined;
}

function toHistoryData(
  queryKey: string,
  profile: string,
  activation: string,
  hist: PPResult,
  sum?: PPResult,
): HistoryData {
  const ok =
    hist.code === 'OK' &&
    hist.profile_id === profile &&
    hist.activation_id === activation;
  const dropsToday = readDropsToday(sum);
  if (!ok) {
    return {
      key: queryKey,
      rows: [],
      next: '',
      total: 0,
      dropsToday,
      error: 'Falhou a leitura do histórico.',
    };
  }
  return {
    key: queryKey,
    rows: hist.data?.history || [],
    next: hist.data?.next_cursor || '',
    total: hist.data?.total || 0,
    dropsToday,
    at: new Date().toISOString(),
  };
}

type HistoryQueryInput = {
  profile: string;
  activation: string;
  deviceId: string;
  reason: string;
  period: HistoryPeriod;
  page: number;
  onResetPage: () => void;
  active?: boolean;
  refresh?: number;
  reload: number;
};

function fetchHistoryPage(q: HistoryQueryInput, cursor: string) {
  return Promise.all([
    Promise.resolve().then(() =>
      pppoeAPI.history(
        q.profile,
        q.activation,
        q.deviceId,
        '',
        q.reason,
        0,
        cursor,
        q.period,
      ),
    ),
    Promise.resolve()
      .then(() => pppCatalogAPI.summary(q.profile, q.activation, q.deviceId))
      .catch(() => undefined),
  ]);
}

export function useHistoryData(q: HistoryQueryInput) {
  const [data, setData] = useState<HistoryData>();
  const cursorsRef = useRef<{ ctx: string; map: Record<number, string> }>({
    ctx: '',
    map: { 1: '' },
  });
  const resetPageRef = useLatestRef(q.onResetPage);
  const {
    profile,
    activation,
    deviceId,
    reason,
    period,
    page,
    active,
    refresh,
    reload,
  } = q;
  const ctxKey = [profile, activation, deviceId, reason, period].join('|');
  const queryKey = [ctxKey, page].join('|');
  useEffect(() => {
    if (active === false) return;
    if (cursorsRef.current.ctx !== ctxKey)
      cursorsRef.current = { ctx: ctxKey, map: { 1: '' } };
    let alive = true;
    const cursor = cursorsRef.current.map[page] || '';
    void fetchHistoryPage(
      {
        profile,
        activation,
        deviceId,
        reason,
        period,
        page,
        onResetPage: resetPageRef.current,
        active,
        refresh,
        reload,
      },
      cursor,
    )
      .then(([hist, sum]) => {
        if (!alive) return;
        if (hist.code === 'CURSOR_INVALID' && page > 1) {
          cursorsRef.current = { ctx: ctxKey, map: { 1: '' } };
          resetPageRef.current();
          return;
        }
        const parsed = toHistoryData(queryKey, profile, activation, hist, sum);
        if (parsed.next) cursorsRef.current.map[page + 1] = parsed.next;
        setData(parsed);
      })
      .catch(() => {
        if (alive)
          setData({
            key: queryKey,
            rows: [],
            next: '',
            total: 0,
            error: 'Falhou a leitura do histórico.',
          });
      });
    return () => {
      alive = false;
    };
  }, [
    queryKey,
    ctxKey,
    page,
    reload,
    active,
    refresh,
    profile,
    activation,
    deviceId,
    reason,
    period,
    resetPageRef,
  ]);
  return data;
}
