import { useLatestRef } from '../../shared/hooks/use-latest-ref';
import { useScreenActive } from '../../shared/screen-visibility';
import {
  useCallback,
  useMemo,
  useState,
  type ReactNode,
  type SetStateAction,
} from 'react';
import type { Device } from '../equipment/equipment-api';
import type { InventoryState } from './inventory-selection-state';
import {
  columns,
  defaultColumns,
  inventoryModelLabel,
  inventorySortValue,
  isDeviceInMaintenance,
} from './inventory-columns';
import {
  deviceRoute,
  useWorkspace,
  type WorkspaceActions,
} from '../../shared/workspace-context';
import {
  INVENTORY_SHOW_CONFIG,
  inventoryFilters,
  normalizeInventoryPreference,
} from './inventory-table-filters';
import {
  useInventoryOverviewFilter,
  type OverviewInventoryScope,
} from './inventory-overview-filter';
import { OverviewFilter } from '../../shared/ui/OverviewFilter';
import { GroupedInventoryView } from './inventory-grouped';
import { Checkbox } from '../../shared/ui/Checkbox';
import {
  contextMenuPoint,
  isContextMenuKey,
} from '../../shared/ui/context-menu-utils';
import { DataTable } from '../../shared/ui/DataTable';
import {
  filterTableRows,
  sortTableRows,
  type TableColumn,
  type TableRow,
  type TablePreference,
} from '../../shared/ui/table-model';
import { useTableShow } from '../../shared/ui/use-table-show';
import {
  equipmentDisplayState,
  noAccessState,
} from '../equipment/equipment-access-state';
import { RadioRoles } from '../equipment/radio-contract';
import { useTablePreference } from '../../shared/ui/table-preferences';

const inventoryTableColumns: TableColumn[] = [
  { id: 'column-0', label: '', index: 0, fixed: true },
  { id: 'equipment', label: 'Equipamento', index: 1, fixed: true },
  ...columns.map((column, i) => ({
    id: column.id,
    label: column.label,
    index: i + 2,
    fixed: false,
  })),
];

function useInventoryPreference(
  preference?: ReturnType<typeof useTablePreference>,
) {
  const local = useTablePreference(preference ? '' : 'equipment', {
    columns: defaultColumns.slice(1),
    filters: {},
    search: '',
    sort: null,
    manual: [],
    page_size: 50,
  });
  const basePref = preference || local;
  const baseChange = basePref.change;
  const change = useCallback(
    (next: SetStateAction<TablePreference>) => {
      baseChange((prev) =>
        normalizeInventoryPreference(
          prev,
          typeof next === 'function' ? next(prev) : next,
        ),
      );
    },
    [baseChange],
  );
  return useMemo(() => ({ ...basePref, change }), [basePref, change]);
}

function useVisibleOpening() {
  const [openingId, setOpeningId] = useState('');
  const active = useScreenActive();
  const [wasActive, setWasActive] = useState(active);
  if (active !== wasActive) {
    setWasActive(active);
    if (!active) setOpeningId('');
  }

  return [openingId, setOpeningId] as const;
}

function useInventoryRows(p: InventoryState) {
  const ws = useWorkspace();
  const [openingId, setOpeningId] = useVisibleOpening();
  const [wasOpen, setWasOpen] = useState(p.detailOpen);
  if (p.detailOpen !== wasOpen) {
    setWasOpen(p.detailOpen);
    if (!p.detailOpen) setOpeningId('');
  }
  const latest = useLatestRef({ p, ws });
  const openDevice = useCallback(
    (d: Device) => {
      setOpeningId(d.id);
      latest.current.p.openDevice(d);
    },
    [latest, setOpeningId],
  );
  const openTab = useCallback(
    (id: string, name: string, foreground = false) => {
      const workspace = latest.current.ws;
      if (!workspace) return false;
      workspace.openInNewTab(deviceRoute(id), name, foreground);
      return true;
    },
    [latest],
  );
  const openMenu = useCallback(
    (...args: Parameters<WorkspaceActions['openDeviceContextMenu']>) => {
      latest.current.ws?.openDeviceContextMenu(...args);
    },
    [latest],
  );
  const setOne = useCallback(
    (d: Device, checked: boolean) =>
      latest.current.p.setSelectedRows((old) => {
        const next = { ...old };
        if (checked) next[d.id] = d;
        else delete next[d.id];
        return next;
      }),
    [latest],
  );
  const { devices, displayNow, credentials, selectedRows } = p;
  return useMemo(
    () =>
      devices.map((d) =>
        renderInventoryRow({
          d,
          p: { displayNow, credentials, selectedRows },
          openTab,
          openMenu,
          opening: openingId === d.id,
          openDevice,
          setOne,
        }),
      ),
    [
      devices,
      displayNow,
      credentials,
      selectedRows,
      openingId,
      openTab,
      openMenu,
      openDevice,
      setOne,
    ],
  );
}

function useSyncedInventoryControls(
  preference: ReturnType<typeof useTablePreference> | undefined,
  rows: TableRow[],
  p: InventoryState,
  filters: ReturnType<typeof inventoryFilters>,
  showCpes: boolean,
) {
  const activePref = useInventoryPreference(preference);
  const preferenceState = activePref.state;
  const baseMatched = useMemo(
    () =>
      filterTableRows(rows, inventoryTableColumns, preferenceState, filters),
    [rows, preferenceState, filters],
  );
  const show = useTableShow(
    INVENTORY_SHOW_CONFIG,
    baseMatched,
    showCpes ? 'cpes' : undefined,
  );
  const sortedVisible = useMemo(
    () =>
      sortTableRows(
        rows,
        show.visibleRows,
        inventoryTableColumns,
        preferenceState,
      ),
    [rows, show.visibleRows, preferenceState],
  );
  const prefChange = activePref.change;
  const changeWithRoleSync = useCallback(
    (updater: SetStateAction<TablePreference>) => {
      const next =
        typeof updater === 'function' ? updater(preferenceState) : updater;
      if (
        next.filters.role === RadioRoles.cpe &&
        preferenceState.filters.role !== RadioRoles.cpe
      ) {
        show.setItemShown('cpes', true);
      }
      prefChange(updater);
    },
    [prefChange, preferenceState, show],
  );
  const prefForControls = useMemo(
    () => ({ ...activePref, change: changeWithRoleSync }),
    [activePref, changeWithRoleSync],
  );
  return {
    baseMatched,
    show,
    sortedVisible,
    preferenceState,
    changeWithRoleSync,
    prefForControls,
    tableContent: useInventoryTableContent(
      rows,
      p.ready && !p.listError && p.devices.length === 0,
    ),
  };
}

export function InventoryTable({
  p,
  preference,
  viewMode = 'table',
  topNotice,
  overviewScope,
}: {
  p: InventoryState;
  preference?: ReturnType<typeof useTablePreference>;
  viewMode?: 'table' | 'group';
  topNotice?: (noAccessCount: number) => ReactNode;
  overviewScope?: OverviewInventoryScope;
}) {
  const { filter, filteredRows } = useInventoryOverviewFilter(
    useInventoryRows(p),
    p.devices,
    overviewScope,
  );
  const { models, groups } = p;
  const filters = useMemo(
    () => inventoryFilters({ models, groups }),
    [models, groups],
  );
  const {
    baseMatched,
    show,
    sortedVisible,
    preferenceState,
    changeWithRoleSync,
    prefForControls,
    tableContent,
  } = useSyncedInventoryControls(
    preference,
    filteredRows,
    p,
    filters,
    filter === 'cpe-offline',
  );
  const cpeCount = useMemo(
    () =>
      baseMatched.filter((r) => r.props['data-role'] === RadioRoles.cpe).length,
    [baseMatched],
  );
  const noAccessCount = useMemo(
    () =>
      show.visibleRows.filter((r) => r.props['data-pulse'] === noAccessState)
        .length,
    [show.visibleRows],
  );
  return (
    <>
      {topNotice?.(noAccessCount)}
      {filter && <OverviewFilter shortcut={filter} />}
      <div className="inventory-standard">
        {p.total >= 5000 && <p role="status">Limite de 5.000 equipamentos</p>}
        {viewMode === 'group' ? (
          <GroupedInventoryView
            p={p}
            allColumns={inventoryTableColumns}
            defaults={defaultColumns.slice(1)}
            filters={filters}
            state={preferenceState}
            change={changeWithRoleSync}
            show={show}
            visibleRows={sortedVisible}
          />
        ) : (
          <DataTable
            tableId="equipment"
            preference={prefForControls}
            showConfig={INVENTORY_SHOW_CONFIG}
            externalShow={show}
            emptyMessage={(state, hasRows) =>
              emptyInventoryMessage(
                state,
                hasRows,
                cpeCount,
                show.shownMap.cpes === false,
              )
            }
            manual
            ready={p.ready}
            defaultColumns={defaultColumns.slice(1)}
            filters={filters}
            selection={inventorySelection(p)}
            aria-label="Lista de equipamentos"
          >
            {tableContent}
          </DataTable>
        )}
      </div>
    </>
  );
}

function useInventoryTableContent(rows: ReactNode[], empty: boolean) {
  return useMemo(
    () => [
      <thead key="columns">
        <tr>
          <th className="inventory-check"></th>
          <th data-column="equipment">Equipamento</th>
          {columns.map((column) => (
            <th key={column.id} data-column={column.id}>
              {column.label}
            </th>
          ))}
        </tr>
      </thead>,
      <tbody key="rows">
        {rows}
        {empty && (
          <tr>
            <td colSpan={columns.length + 2}>Nenhum equipamento cadastrado</td>
          </tr>
        )}
      </tbody>,
    ],
    [rows, empty],
  );
}

function inventoryRowTarget(d: Device, inMaint: boolean) {
  return {
    id: d.id,
    name: d.name,
    role: d.role,
    address: d.address,
    revision: d.revision,
    active: d.active,
    note: d.note,
    inMaintenance: inMaint,
  };
}

function inventoryNameCell(d: Device, inMaint: boolean, opening: boolean) {
  return (
    <td title={d.name}>
      {d.name}
      {inMaint && (
        <span
          className="tag-manut"
          title={d.maintenance?.reason || 'Em manutenção'}
        >
          Manutenção
        </span>
      )}
      {!d.active && <span className="muted"> (inativo)</span>}
      {opening && <span className="state"> · Abrindo…</span>}
    </td>
  );
}

function renderInventoryRow({
  d,
  p,
  openTab,
  openMenu,
  opening,
  openDevice,
  setOne,
}: {
  d: Device;
  p: Pick<InventoryState, 'displayNow' | 'credentials' | 'selectedRows'>;
  openTab: (id: string, name: string, foreground?: boolean) => boolean;
  openMenu: WorkspaceActions['openDeviceContextMenu'];
  opening: boolean;
  openDevice: (d: Device) => void;
  setOne: (d: Device, checked: boolean) => void;
}) {
  const inMaint = isDeviceInMaintenance(d, p.displayNow);
  const ctx = inventoryRowTarget(d, inMaint);
  return (
    <tr
      key={d.id}
      data-device-id={d.id}
      data-row-id={d.id}
      data-active={d.active}
      data-inativa={!d.active ? '' : undefined}
      data-maintenance={inMaint ? 'true' : 'false'}
      data-pulse={equipmentDisplayState(d, p.displayNow) || '—'}
      data-role={d.role}
      data-group={d.group_id || ''}
      data-model={inventoryModelLabel(d)}
      className={opening ? 'click opening' : 'click'}
      tabIndex={0}
      onClick={(e) => {
        if ((e.ctrlKey || e.metaKey) && openTab(d.id, d.name, e.shiftKey))
          return;
        openDevice(d);
      }}
      onAuxClick={(e) => {
        if (
          e.button !== 1 ||
          (e.target as HTMLElement).closest('button, a, input, select')
        )
          return;
        e.preventDefault();
        openTab(d.id, d.name, e.shiftKey);
      }}
      onContextMenu={(e) => {
        e.preventDefault();
        openMenu(ctx, e.clientX, e.clientY);
      }}
      onKeyDown={(e) => {
        if (e.target !== e.currentTarget) return;
        if (isContextMenuKey(e)) {
          e.preventDefault();
          const pt = contextMenuPoint(e.currentTarget);
          openMenu(ctx, pt.x, pt.y);
          return;
        }
        if (e.key === 'Enter' || e.key === ' ') {
          e.preventDefault();
          openDevice(d);
        }
      }}
    >
      <td className="inventory-check">
        <Checkbox
          aria-label={`Selecionar ${d.name}`}
          checked={Boolean(p.selectedRows[d.id])}
          onChange={(e) => setOne(d, e.target.checked)}
        />
      </td>
      {inventoryNameCell(d, inMaint, opening)}
      {columns.map((column) => {
        const context = {
          device: d,
          now: p.displayNow,
          credentials: p.credentials,
        };
        const value = column.cell(context);
        return (
          <td
            key={column.id}
            data-value={inventorySortValue(column.id, context)}
            className={
              ['group', 'model'].includes(column.id)
                ? 'table-text-long'
                : undefined
            }
            title={typeof value === 'string' ? value : undefined}
          >
            {value}
          </td>
        );
      })}
    </tr>
  );
}

function emptyInventoryMessage(
  state: TablePreference,
  hasRows: boolean,
  hiddenCPEs: number,
  hidingCPEs: boolean,
) {
  const hasVisibleFilter = Object.values(state.filters).some(Boolean);
  if (state.search || hasVisibleFilter) return 'Nenhum equipamento encontrado';
  if (!hasRows) return 'Nenhum equipamento cadastrado';
  return hidingCPEs && hiddenCPEs > 0
    ? 'Nenhum equipamento encontrado'
    : 'Nenhum equipamento ativo';
}

function inventorySelection(p: InventoryState) {
  return {
    ids: Object.keys(p.selectedRows),
    change: (ids: string[]) =>
      p.setSelectedRows(
        Object.fromEntries(
          p.devices.filter((d) => ids.includes(d.id)).map((d) => [d.id, d]),
        ),
      ),
  };
}
