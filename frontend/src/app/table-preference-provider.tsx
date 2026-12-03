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
  account?: string;
  children: ReactNode;
}) {
  const port = useMemo(
    () =>
      p.profile && p.activation
        ? {
            scope: `${p.profile}|${p.activation}`,
            account: p.account || p.profile,
            saveImmediately: true,
            load: async (id: string) =>
              readLocalTable(localTableKey(p.profile, id)),
            save: async (id: string, state: TablePreference) =>
              saveLocalTable(localTableKey(p.profile, id), state),
          }
        : undefined,
    [p.profile, p.activation, p.account],
  );
  return (
    <TablePreferences.Provider value={port} key={port?.scope}>
      {p.children}
    </TablePreferences.Provider>
  );
}
