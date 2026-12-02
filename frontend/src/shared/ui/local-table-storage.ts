import type { TablePreference } from './table-model';

export function localTableKey(profile: string, id: string) {
  return JSON.stringify(['infradesktop.table', profile, id]);
}

export function readLocalTable(key: string): TablePreference | undefined {
  const saved = JSON.parse(
    localStorage.getItem(key) || 'null',
  ) as TablePreference | null;
  return saved && Array.isArray(saved.columns) ? saved : undefined;
}

export function saveLocalTable(key: string, state: TablePreference) {
  localStorage.setItem(key, JSON.stringify(state));
}
