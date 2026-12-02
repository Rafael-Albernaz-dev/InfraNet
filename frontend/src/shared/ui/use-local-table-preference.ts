import { useCallback, useState, type SetStateAction } from 'react';
import type { TablePreference } from './table-model';
import { useLatestRef } from '../hooks/use-latest-ref';
import {
  localTableKey,
  readLocalTable,
  saveLocalTable,
} from './local-table-storage';

function load(key: string, initial: TablePreference): TablePreference {
  try {
    const saved = readLocalTable(key);
    return { ...initial, ...saved };
  } catch {
    return initial;
  }
}

export function useLocalTablePreference(
  profile: string,
  id: string,
  initial: TablePreference,
) {
  const key = localTableKey(profile, id);
  const [stored, setStored] = useState(() => ({
    key,
    value: load(key, initial),
  }));
  const [failure, setFailure] = useState('');
  const state = stored.key === key ? stored.value : load(key, initial);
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
