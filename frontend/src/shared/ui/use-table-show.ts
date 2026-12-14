import { useCallback, useContext, useMemo, useState } from 'react';
import {
  localShowKey,
  readLocalShow,
  saveLocalShow,
} from './local-table-storage';
import type { TableRow, TableShowConfig } from './table-model';
import { TablePreferences } from './table-preferences';

export type TableShowReason = {
  id: string;
  label: string;
  count: number;
};

export type TableShowResult = {
  shownMap: Record<string, boolean>;
  visibleRows: TableRow[];
  counts: Record<string, number>;
  hiddenTypesCount: number;
  hiddenRowsCount: number;
  hiddenReasons: TableShowReason[];
  setItemShown: (id: string, shown: boolean) => void;
  showAll: () => void;
  resetDefaults: () => void;
};

function defaultShownMap(config?: TableShowConfig): Record<string, boolean> {
  if (!config) return {};
  return Object.fromEntries(config.items.map((i) => [i.id, i.defaultShown]));
}

function loadStoredShowMap(
  storageKey: string,
  config?: TableShowConfig,
): Record<string, boolean> {
  const base = defaultShownMap(config);
  if (!storageKey || typeof localStorage === 'undefined') return base;
  const saved = readLocalShow(storageKey);
  return saved ? { ...base, ...saved } : base;
}

function computeShowEvaluation(
  rows: TableRow[],
  config: TableShowConfig | undefined,
  shownMap: Record<string, boolean>,
) {
  if (!config) {
    return {
      visibleRows: rows,
      counts: {} as Record<string, number>,
      hiddenReasons: [] as TableShowReason[],
      hiddenTypesCount: 0,
      hiddenRowsCount: 0,
    };
  }
  const counts: Record<string, number> = {};
  const hiddenById: Record<string, number> = {};
  for (const item of config.items) {
    counts[item.id] = 0;
    hiddenById[item.id] = 0;
  }
  const visibleRows: TableRow[] = [];
  for (const row of rows) {
    let rowHidden = false;
    for (const item of config.items) {
      if (!item.matches(row)) continue;
      counts[item.id] += 1;
      if (shownMap[item.id] === false) {
        hiddenById[item.id] += 1;
        rowHidden = true;
      }
    }
    if (!rowHidden) visibleRows.push(row);
  }
  const hiddenReasons = config.items
    .filter((i) => shownMap[i.id] === false && hiddenById[i.id] > 0)
    .map((i) => ({ id: i.id, label: i.label, count: hiddenById[i.id] }));
  const hiddenTypesCount = config.items.filter(
    (i) => shownMap[i.id] === false,
  ).length;
  return {
    visibleRows,
    counts,
    hiddenReasons,
    hiddenTypesCount,
    hiddenRowsCount: rows.length - visibleRows.length,
  };
}

/**
 * Manages persisted per-user, per-screen "Mostrar" visibility checkboxes and hidden counts.
 */
export function useTableShow(
  config: TableShowConfig | undefined,
  rows: TableRow[],
  forceShown?: string | readonly string[],
): TableShowResult {
  const port = useContext(TablePreferences);
  const userKey = port?.account || port?.scope || 'anon';
  const storageKey = config?.key ? localShowKey(userKey, config.key) : '';
  const [loadedKey, setLoadedKey] = useState(storageKey);
  const [shownMap, setShownMap] = useState<Record<string, boolean>>(() =>
    loadStoredShowMap(storageKey, config),
  );
  if (storageKey !== loadedKey) {
    setLoadedKey(storageKey);
    setShownMap(loadStoredShowMap(storageKey, config));
  }
  const persist = useCallback(
    (next: Record<string, boolean>) => {
      setShownMap(next);
      if (storageKey && typeof localStorage !== 'undefined') {
        saveLocalShow(storageKey, next);
      }
    },
    [storageKey],
  );
  const setItemShown = useCallback(
    (id: string, shown: boolean) => {
      persist({ ...shownMap, [id]: shown });
    },
    [persist, shownMap],
  );
  const showAll = useCallback(() => {
    if (!config) return;
    persist(Object.fromEntries(config.items.map((i) => [i.id, true])));
  }, [config, persist]);
  const resetDefaults = useCallback(() => {
    if (!config) return;
    const base = defaultShownMap(config);
    setShownMap(base);
    if (storageKey && typeof localStorage !== 'undefined') {
      localStorage.removeItem(storageKey);
    }
  }, [config, storageKey]);
  const effectiveShownMap = useMemo(() => {
    if (!forceShown) return shownMap;
    const ids = typeof forceShown === 'string' ? [forceShown] : forceShown;
    return { ...shownMap, ...Object.fromEntries(ids.map((id) => [id, true])) };
  }, [shownMap, forceShown]);
  const evaluated = useMemo(
    () => computeShowEvaluation(rows, config, effectiveShownMap),
    [rows, config, effectiveShownMap],
  );
  return {
    shownMap: effectiveShownMap,
    ...evaluated,
    setItemShown,
    showAll,
    resetDefaults,
  };
}
