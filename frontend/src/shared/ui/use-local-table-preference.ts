import { useCallback, useState, type SetStateAction } from 'react';
import type { TablePreference } from './table-model';
import { useLatestRef } from '../hooks/use-latest-ref';
import {
  localTableKey,
  readLocalTable,
  saveLocalTable,
} from './local-table-storage';

function load(
  key: string,
  initial: TablePreference,
  additions: readonly string[],
): TablePreference {
  try {
    const saved = readLocalTable(key);
    const state = { ...initial, ...saved };
    if (!additions.length) return state;
    return insertNewDefaults(state, initial.columns, additions);
  } catch {
    return initial;
  }
}

function insertNewDefaults(
  state: TablePreference,
  defaults: string[],
  additions: readonly string[],
) {
  const applied = state.added_columns ?? [];
  const columns = [...state.columns];
  for (const addition of additions) {
    if (applied.includes(addition) || columns.includes(addition)) continue;
    const anchor = defaults
      .slice(0, defaults.indexOf(addition))
      .reverse()
      .find((id) => columns.includes(id));
    columns.splice(
      anchor ? columns.indexOf(anchor) + 1 : columns.length,
      0,
      addition,
    );
  }
  return {
    ...state,
    columns,
    added_columns: [...new Set([...applied, ...additions])],
  };
}

const noAdditions: readonly string[] = [];

export function useLocalTablePreference(
  profile: string,
  id: string,
  initial: TablePreference,
  additions = noAdditions,
) {
  const key = localTableKey(profile, id);
  const [stored, setStored] = useState(() => ({
    key,
    value: load(key, initial, additions),
  }));
  const [failure, setFailure] = useState('');
  const state =
    stored.key === key ? stored.value : load(key, initial, additions);
  const latestRef = useLatestRef(state);
  const change = useCallback(
    (next: SetStateAction<TablePreference>) => {
      const value = typeof next === 'function' ? next(latestRef.current) : next;
      latestRef.current = value;
      setStored({ key, value });
      if (!id) return;
      try {
        saveLocalTable(key, value);
        setFailure('');
      } catch {
        setFailure(key);
      }
    },
    [key, id, latestRef],
  );
  return {
    state,
    change,
    error: failure === key ? 'Não foi possível salvar a arrumação' : '',
    loaded: true,
  };
}
