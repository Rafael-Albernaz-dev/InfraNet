import { useContext, useMemo } from 'react';
import { TablePreferences } from '../../shared/ui/table-preferences';
import type { TablePreference } from '../../shared/ui/table-model';

const legacyTableId = 'radio-tables';
export const apClientTableId = 'radio-tables-cpe-model';
export const cpeModelColumn = 'cpe-model';
const legacyDefaultColumns = Array.from(
  { length: 7 },
  (_, i) => 'column-' + (i + 1),
);
export const apClientDefaultColumns = addModelColumn(legacyDefaultColumns);

function addModelColumn(previous: string[]) {
  if (previous.includes(cpeModelColumn)) return previous;
  const columns = [...previous];
  const cpeLink = columns.indexOf('column-1');
  columns.splice(cpeLink + 1, 0, cpeModelColumn);
  return columns;
}

function withModelColumn(preference: TablePreference): TablePreference {
  return {
    ...preference,
    columns: addModelColumn(preference.columns ?? legacyDefaultColumns),
  };
}

export function useAPClientTablePreferences() {
  const existing = useContext(TablePreferences);
  return useMemo(() => {
    if (!existing) return undefined;
    return {
      ...existing,
      load: async (id: string) => {
        const saved = await existing.load(id);
        if (saved || id !== apClientTableId) return saved;
        const legacy = await existing.load(legacyTableId);
        return legacy && withModelColumn(legacy);
      },
    };
  }, [existing]);
}
