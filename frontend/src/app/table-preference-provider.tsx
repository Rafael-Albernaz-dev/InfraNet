import { useMemo } from 'react';
import type { ReactNode } from 'react';
import { TablePreferences } from '../shared/ui/table-preferences';
import {
  localTableKey,
  readLocalTable,
  saveLocalTable,
} from '../shared/ui/local-table-storage';
import type { TablePreference } from '../shared/ui/table-model';
export function TablePreferenceProvider(p: {
  profile: string;
  activation: string;
  children: ReactNode;
}) {
  const port = useMemo(
    () =>
      p.profile && p.activation
        ? {
            scope: `${p.profile}|${p.activation}`,
            saveImmediately: true,
            load: async (id: string) =>
              readLocalTable(localTableKey(p.profile, id)),
            save: async (id: string, state: TablePreference) =>
              saveLocalTable(localTableKey(p.profile, id), state),
          }
        : undefined,
    [p.profile, p.activation],
  );
  return (
    <TablePreferences.Provider value={port} key={port?.scope}>
      {p.children}
    </TablePreferences.Provider>
  );
}
