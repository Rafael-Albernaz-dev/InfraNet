import { useContext, useMemo } from 'react';
import { TablePreferences } from '../../shared/ui/table-preferences';

const legacyTableId = 'radio-tables';
export const apClientTableId = 'radio-tables-cpe-model';
export const cpeModelColumn = 'cpe-model';
export const apClientDefaultColumns = Array.from(
  { length: 7 },
  (_, i) => 'column-' + (i + 1),
);

export function useAPClientTablePreferences() {
  const existing = useContext(TablePreferences);
  return useMemo(() => {
    if (!existing) return undefined;
    return {
      ...existing,
      load: async (id: string) => {
        const saved = await existing.load(id);
        if (saved || id !== apClientTableId) return saved;
        return existing.load(legacyTableId);
      },
    };
  }, [existing]);
}
