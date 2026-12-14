import { groupTreeOptions, groupContains } from '../equipment/groups';
import type { InventoryState } from './inventory-selection-state';
import type {
  TableFilter,
  TablePreference,
  TableShowConfig,
} from '../../shared/ui/table-model';
import {
  noAccessLabel,
  noAccessState,
} from '../equipment/equipment-access-state';
import { roleGroups } from '../equipment/equipment-role-options';
import { RadioRoles } from '../equipment/radio-contract';

export const HIDE_CPES_FILTER = 'hide_cpes';
export const HIDE_CPES_OFF = 'false';

export const INVENTORY_SHOW_CONFIG: TableShowConfig = {
  key: 'equipamentos',
  items: [
    {
      id: 'cpes',
      label: 'CPEs',
      defaultShown: false,
      note: 'continuam coletadas e abrem pela ficha do AP › Clientes ou pela sessão',
      matches: (r) => r.props['data-role'] === RadioRoles.cpe,
    },
    {
      id: 'inativos',
      label: 'Inativos',
      defaultShown: true,
      matches: (r) => r.props['data-active'] !== true,
    },
    {
      id: 'manutencao',
      label: 'Em manutenção',
      defaultShown: true,
      matches: (r) => r.props['data-maintenance'] === 'true',
    },
    {
      id: 'sem_acesso',
      label: 'Sem acesso',
      defaultShown: true,
      matches: (r) => r.props['data-pulse'] === noAccessState,
    },
  ],
};

export function normalizeInventoryPreference(
  _prev: TablePreference,
  next: TablePreference,
): TablePreference {
  return next;
}

export function inventoryFilters(
  p: Pick<InventoryState, 'models' | 'groups'>,
): TableFilter[] {
  const options = (values: string[]) =>
    values.map((value) => ({ value, label: value }));
  return [
    {
      id: 'status',
      label: 'Estado',
      options: [
        { value: 'ONLINE', label: 'ONLINE' },
        { value: 'OFFLINE', label: 'OFFLINE' },
        { value: noAccessState, label: noAccessLabel },
        { value: 'unknown', label: 'Sem estado' },
      ],
      matches: (r, v) => r.props['data-pulse'] === (v === 'unknown' ? '—' : v),
    },
    {
      id: 'role',
      label: 'Papel',
      options: roleGroups.flatMap(([, roles]) =>
        roles.map(([value, label]) => ({ value, label })),
      ),
      matches: (r, v) => r.props['data-role'] === v,
    },
    {
      id: 'model',
      label: 'Modelo',
      options: options(p.models),
      matches: (r, v) => r.props['data-model'] === v,
    },
    {
      id: 'group',
      label: 'Grupos',
      multiple: true,
      options: [
        { value: 'none', label: 'Sem grupo' },
        ...groupTreeOptions(p.groups || []),
      ],
      matches: (r, v) =>
        v
          .split(',')
          .some((id) =>
            id === 'none'
              ? !r.props['data-group']
              : groupContains(
                  p.groups || [],
                  id,
                  String(r.props['data-group'] || ''),
                ),
          ),
    },
  ];
}
