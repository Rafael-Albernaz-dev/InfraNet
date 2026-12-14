import { useCallback, useMemo, type SetStateAction } from 'react';
import { Button } from '../../shared/ui/Button';
import { StateNotice } from '../../shared/ui/StateNotice';
import type { TablePreference } from '../../shared/ui/table-model';
import { useTablePreference } from '../../shared/ui/table-preferences';
import { noAccessState } from '../equipment/equipment-access-state';
import { defaultColumns } from './inventory-columns';
import type { OverviewInventoryScope } from './inventory-overview-filter';
import { InventoryTable } from './inventory-table';
import { normalizeInventoryPreference } from './inventory-table-filters';
import type { InventoryState } from './inventory-selection-state';

export function InventoryAccessTable({
  p,
  viewMode = 'table',
  overviewScope,
}: {
  p: InventoryState;
  viewMode?: 'table' | 'group';
  overviewScope?: OverviewInventoryScope;
}) {
  const raw = useTablePreference('equipment', {
    columns: defaultColumns.slice(1),
    filters: {},
    search: '',
    sort: null,
    manual: [],
    page_size: 50,
  });
  const rawChange = raw.change;
  const change = useCallback(
    (next: SetStateAction<TablePreference>) => {
      rawChange((prev) =>
        normalizeInventoryPreference(
          prev,
          typeof next === 'function' ? next(prev) : next,
        ),
      );
    },
    [rawChange],
  );
  const preference = useMemo(() => ({ ...raw, change }), [raw, change]);
  const show = () =>
    preference.change((old) => ({
      ...old,
      search: '',
      filters: { status: noAccessState },
    }));
  return (
    <InventoryTable
      p={p}
      preference={preference}
      viewMode={viewMode}
      overviewScope={overviewScope}
      topNotice={(count) =>
        count > 0 && (
          <StateNotice>
            <b className="st-aviso">
              {count === 1
                ? '1 equipamento sem acesso:'
                : `${count} equipamentos sem acesso:`}
            </b>{' '}
            {count === 1
              ? 'responde ao ping, mas recusa o login.'
              : 'respondem ao ping, mas recusam o login.'}{' '}
            Confira a credencial. <Button onClick={show}>Ver</Button>
          </StateNotice>
        )
      }
    />
  );
}
