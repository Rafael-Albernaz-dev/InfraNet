import { Button } from '../../shared/ui/Button';
import { StateNotice } from '../../shared/ui/StateNotice';
import { useTablePreference } from '../../shared/ui/table-preferences';
import {
  equipmentDisplayState,
  noAccessState,
} from '../equipment/equipment-access-state';
import { defaultColumns } from './inventory-columns';
import { InventoryTable } from './inventory-table';
import type { InventoryState } from './inventory-selection-state';

export function InventoryAccessTable({ p }: { p: InventoryState }) {
  const preference = useTablePreference('equipment', {
    columns: defaultColumns.slice(1),
    filters: {},
    search: '',
    sort: null,
    manual: [],
    page_size: 50,
  });
  const count = p.devices.filter(
    (d) => equipmentDisplayState(d, p.displayNow) === noAccessState,
  ).length;
  const show = () =>
    preference.change((old) => ({
      ...old,
      filters: { ...old.filters, status: noAccessState },
    }));
  return (
    <>
      {count > 0 && (
        <StateNotice>
          {count === 1
            ? '1 equipamento sem acesso: responde ao ping, mas recusa o login.'
            : `${count} equipamentos sem acesso: respondem ao ping, mas recusam o login.`}{' '}
          Confira a credencial. <Button onClick={show}>Ver</Button>
        </StateNotice>
      )}
      <InventoryTable p={p} preference={preference} />
    </>
  );
}
