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
  HIDE_CPES_FILTER,
  inventoryFilters,
  isHideCPEs,
  normalizeInventoryPreference,
  withHideCPEs,
} from './inventory-table-filters';
import { Checkbox } from '../../shared/ui/Checkbox';
import { DataTable } from '../../shared/ui/DataTable';
import {
  filterTableRows,
  type TableColumn,
  type TablePreference,
} from '../../shared/ui/table-model';
import {
  equipmentDisplayState,
  noAccessState,
} from '../equipment/equipment-access-state';
import { RadioRoles } from '../equipment/radio-contract';
import { useTablePreference } from '../../shared/ui/table-preferences';

const HIDE_CPE_TOOLTIP =
  'As CPEs continuam cadastradas, coletadas e acessíveis pela ficha do AP › Clientes e pela sessão PPPoE';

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

function HideCPEsControl({
  checked,
  count,
  onToggle,
}: {
  checked: boolean;
  count: number;
  onToggle: (next: boolean) => void;
}) {
  return (
    <label title={HIDE_CPE_TOOLTIP}>
      <Checkbox
        checked={checked}
        onChange={(e) => onToggle(e.target.checked)}
      />
      {`Ocultar CPEs (${count})`}
    </label>
  );
}

function HiddenCPEsNotice({ count }: { count: number }) {
  return (
    <p className="muted">
      {count === 1
        ? '1 CPE oculta desta lista. Ela continua sendo coletada e abre pela ficha do AP › Clientes ou pela sessão PPPoE.'
        : `${count} CPEs ocultas desta lista. Elas continuam sendo coletadas e abrem pela ficha do AP › Clientes ou pela sessão PPPoE.`}
    </p>
  );
}

function inventoryRowCounts(
  rows: ReturnType<typeof renderInventoryRow>[],
  state: TablePreference,
  filters: ReturnType<typeof inventoryFilters>,
) {
  const otherFilters = filters.filter((f) => f.id !== HIDE_CPES_FILTER);
  const matchedBase = filterTableRows(
    rows,
    inventoryTableColumns,
    state,
    otherFilters,
  );
  const hideCPEs = isHideCPEs(state.filters);
  const cpeCount = matchedBase.filter(
    (r) => r.props['data-role'] === RadioRoles.cpe,
  ).length;
  const visibleRows = hideCPEs
    ? matchedBase.filter((r) => r.props['data-role'] !== RadioRoles.cpe)
    : matchedBase;
  const noAccessCount = visibleRows.filter(
    (r) => r.props['data-pulse'] === noAccessState,
  ).length;
  return { hideCPEs, cpeCount, noAccessCount };
}

export function InventoryTable({
  p,
  preference,
  topNotice,
}: {
  p: InventoryState;
  preference?: ReturnType<typeof useTablePreference>;
  topNotice?: (noAccessCount: number) => ReactNode;
}) {
  const activePref = useInventoryPreference(preference);
  const ws = useWorkspace();
  const [openingId, setOpeningId] = useState('');
  const [wasOpen, setWasOpen] = useState(p.detailOpen);
  if (p.detailOpen !== wasOpen) {
    setWasOpen(p.detailOpen);
    if (!p.detailOpen) setOpeningId('');
  }
  const openDevice = (d: Device) => {
    setOpeningId(d.id);
    p.openDevice(d);
  };
  const setOne = (d: Device, checked: boolean) =>
    p.setSelectedRows((old) => {
      const next = { ...old };
      if (checked) next[d.id] = d;
      else delete next[d.id];
      return next;
    });
  const rows = p.devices.map((d) =>
    renderInventoryRow({
      d,
      p,
      ws,
      opening: openingId === d.id,
      openDevice,
      setOne,
    }),
  );
  const filters = inventoryFilters(p);
  const { hideCPEs, cpeCount, noAccessCount } = inventoryRowCounts(
    rows,
    activePref.state,
    filters,
  );
  return (
    <>
      {topNotice?.(noAccessCount)}
      <div className="inventory-standard">
        {p.total >= 5000 && <p role="status">Limite de 5.000 equipamentos</p>}
        <DataTable
          tableId="equipment"
          preference={activePref}
          emptyMessage={(state, hasRows) =>
            emptyInventoryMessage(state, hasRows, cpeCount)
          }
          manual
          ready={p.ready}
          defaultColumns={defaultColumns.slice(1)}
          filters={filters}
          extra={
            <HideCPEsControl
              checked={hideCPEs}
              count={cpeCount}
              onToggle={(checked) =>
                activePref.change((old) => ({
                  ...old,
                  filters: withHideCPEs(old.filters, checked),
                }))
              }
            />
          }
          selection={inventorySelection(p)}
          aria-label="Lista de equipamentos"
        >
          <thead>
            <tr>
              <th className="inventory-check"></th>
              <th data-column="equipment">Equipamento</th>
              {columns.map((column) => (
                <th key={column.id} data-column={column.id}>
                  {column.label}
                </th>
              ))}
            </tr>
          </thead>
          <tbody>
            {rows}
            {p.ready && !p.listError && !p.devices.length && (
              <tr>
                <td colSpan={columns.length + 2}>
                  Nenhum equipamento cadastrado
                </td>
              </tr>
            )}
          </tbody>
        </DataTable>
        {hideCPEs && cpeCount > 0 && <HiddenCPEsNotice count={cpeCount} />}
      </div>
    </>
  );
}

function renderInventoryRow({
  d,
  p,
  ws,
  opening,
  openDevice,
  setOne,
}: {
  d: Device;
  p: InventoryState;
  ws?: WorkspaceActions;
  opening: boolean;
  openDevice: (d: Device) => void;
  setOne: (d: Device, checked: boolean) => void;
}) {
  const inMaint = isDeviceInMaintenance(d, p.displayNow);
  return (
    <tr
      key={d.id}
      data-device-id={d.id}
      data-row-id={d.id}
      data-active={d.active}
      data-inativa={!d.active ? '' : undefined}
      data-pulse={equipmentDisplayState(d, p.displayNow) || '—'}
      data-role={d.role}
      data-group={d.group_id || ''}
      data-model={inventoryModelLabel(d)}
      className={opening ? 'click opening' : 'click'}
      tabIndex={0}
      onClick={(e) => {
        if ((e.ctrlKey || e.metaKey) && ws) {
          ws.openInNewTab(deviceRoute(d.id), d.name);
          return;
        }
        openDevice(d);
      }}
      onContextMenu={(e) => {
        e.preventDefault();
        ws?.openDeviceContextMenu(
          {
            id: d.id,
            name: d.name,
            address: d.address,
            revision: d.revision,
            active: d.active,
            note: d.note,
            inMaintenance: inMaint,
          },
          e.clientX,
          e.clientY,
        );
      }}
      onKeyDown={(e) => {
        if (e.target !== e.currentTarget) return;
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
      <td>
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
      {columns.map((column) => (
        <td
          key={column.id}
          data-value={inventorySortValue(column.id, {
            device: d,
            now: p.displayNow,
            credentials: p.credentials,
          })}
        >
          {column.cell({
            device: d,
            now: p.displayNow,
            credentials: p.credentials,
          })}
        </td>
      ))}
    </tr>
  );
}

function emptyInventoryMessage(
  state: TablePreference,
  hasRows: boolean,
  hiddenCPEs: number,
) {
  const hasVisibleFilter = Object.entries(state.filters).some(
    ([id, value]) => id !== HIDE_CPES_FILTER && Boolean(value),
  );
  if (state.search || hasVisibleFilter) return 'Nenhum equipamento encontrado';
  if (!hasRows) return 'Nenhum equipamento cadastrado';
  return isHideCPEs(state.filters) && hiddenCPEs > 0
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
