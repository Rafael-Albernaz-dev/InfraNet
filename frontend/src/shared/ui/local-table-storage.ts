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

export function localShowKey(user: string, screenKey: string) {
  return JSON.stringify(['infradesktop.show', user, screenKey]);
}

export function readLocalShow(
  key: string,
): Record<string, boolean> | undefined {
  try {
    const raw = JSON.parse(localStorage.getItem(key) || 'null') as unknown;
    return raw && typeof raw === 'object' && !Array.isArray(raw)
      ? (raw as Record<string, boolean>)
      : undefined;
  } catch {
    return undefined;
  }
}

export function saveLocalShow(key: string, state: Record<string, boolean>) {
  localStorage.setItem(key, JSON.stringify(state));
}
