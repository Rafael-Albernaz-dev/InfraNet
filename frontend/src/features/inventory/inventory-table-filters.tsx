import { groupTreeOptions, groupContains } from '../equipment/groups';
import type { InventoryState } from './inventory-selection-state';
import type { TableFilter, TablePreference } from '../../shared/ui/table-model';
import {
  noAccessLabel,
  noAccessState,
} from '../equipment/equipment-access-state';
import { roleGroups } from '../equipment/equipment-role-options';
import { RadioRoles } from '../equipment/radio-contract';

export const HIDE_CPES_FILTER = 'hide_cpes';
export const HIDE_CPES_OFF = 'false';

export function isHideCPEs(filters: Record<string, string>): boolean {
  return filters[HIDE_CPES_FILTER] !== HIDE_CPES_OFF;
}

export function withHideCPEs(
  filters: Record<string, string>,
  hide: boolean,
): Record<string, string> {
  const next = { ...filters };
  if (hide) delete next[HIDE_CPES_FILTER];
  else next[HIDE_CPES_FILTER] = HIDE_CPES_OFF;
  return next;
}

export function normalizeInventoryPreference(
  prev: TablePreference,
  next: TablePreference,
): TablePreference {
  if (
    next.filters.role === RadioRoles.cpe &&
    prev.filters.role !== RadioRoles.cpe
  ) {
    return { ...next, filters: withHideCPEs(next.filters, false) };
  }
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
      label: 'Grupo',
      options: [
        { value: 'none', label: 'Sem grupo' },
        ...groupTreeOptions(p.groups || []),
      ],
      matches: (r, v) =>
        v === 'none'
          ? !r.props['data-group']
          : groupContains(
              p.groups || [],
              v,
              String(r.props['data-group'] || ''),
            ),
    },
    {
      id: 'inactive',
      label: 'Mostrar inativos',
      checkbox: true,
      always: true,
      options: [{ value: 'all', label: 'Mostrar inativos' }],
      matches: (r, v) => v === 'all' || r.props['data-active'] === true,
    },
    {
      id: HIDE_CPES_FILTER,
      label: 'Ocultar CPEs',
      hidden: true,
      always: true,
      options: [{ value: HIDE_CPES_OFF, label: 'Mostrar CPEs' }],
      matches: (r, v) =>
        v === HIDE_CPES_OFF || r.props['data-role'] !== RadioRoles.cpe,
    },
  ];
}
