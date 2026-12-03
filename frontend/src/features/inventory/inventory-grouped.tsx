import { cloneElement, useMemo } from 'react';
import { Button } from '../../shared/ui/Button';
import { Checkbox } from '../../shared/ui/Checkbox';
import { DataTable } from '../../shared/ui/DataTable';
import { TableControls } from '../../shared/ui/TableControls';
import {
  rowCells,
  type TableColumn,
  type TableFilter,
  type TablePreference,
  type TableRow,
} from '../../shared/ui/table-model';
import { TableShowControl, TableShowFooter } from '../../shared/ui/table-show';
import type { TableShowResult } from '../../shared/ui/use-table-show';
import { noAccessState } from '../equipment/equipment-access-state';
import { groupOptions, type Group } from '../equipment/groups';
import type { InventoryState } from './inventory-selection-state';
import { INVENTORY_SHOW_CONFIG } from './inventory-table-filters';

type DeviceGroupBucket = {
  key: string;
  label: string;
  rows: TableRow[];
  online: number;
  offline: number;
  noAccess: number;
};

function groupLabelMap(groups: Group[]) {
  const ordered = groupOptions(groups);
  return {
    orderedIds: ordered.map((g) => g.value),
    labels: new Map(ordered.map((g) => [g.value, g.label])),
  };
}

function buildGroupBuckets(
  visibleRows: TableRow[],
  groups: Group[],
): DeviceGroupBucket[] {
  const { orderedIds, labels } = groupLabelMap(groups);
  const map = new Map<string, DeviceGroupBucket>();
  const ensureBucket = (key: string, label: string) => {
    let bucket = map.get(key);
    if (!bucket) {
      bucket = { key, label, rows: [], online: 0, offline: 0, noAccess: 0 };
      map.set(key, bucket);
    }
    return bucket;
  };
  for (const row of visibleRows) {
    const rawGroup = String(row.props['data-group'] || '');
    const key = rawGroup && labels.has(rawGroup) ? rawGroup : '__none__';
    const label =
      key === '__none__' ? 'Sem grupo' : labels.get(key) || 'Sem grupo';
    const bucket = ensureBucket(key, label);
    bucket.rows.push(row);
    const pulse = String(row.props['data-pulse'] || '');
    if (pulse === 'ONLINE') bucket.online += 1;
    else if (pulse === 'OFFLINE') bucket.offline += 1;
    else if (pulse === noAccessState) bucket.noAccess += 1;
  }
  const result: DeviceGroupBucket[] = [];
  for (const id of orderedIds) {
    const b = map.get(id);
    if (b) result.push(b);
  }
  const ungrouped = map.get('__none__');
  if (ungrouped) result.push(ungrouped);
  return result;
}

function GroupSectionHeader({ bucket }: { bucket: DeviceGroupBucket }) {
  const count = bucket.rows.length;
  return (
    <h3 className="grp-tit">
      <span>{bucket.label}</span>
      <small className="muted">
        <span className="st-on">{bucket.online} ONLINE</span> ·{' '}
        <span className="st-off">{bucket.offline} OFFLINE</span>
        {bucket.noAccess > 0 && (
          <>
            {' '}
            · <span className="st-aviso">{bucket.noAccess} sem acesso</span>
          </>
        )}{' '}
        · {count} {count === 1 ? 'equipamento' : 'equipamentos'}
      </small>
    </h3>
  );
}

function nextSort(
  sort: TablePreference['sort'],
  column: string,
): TablePreference['sort'] {
  if (sort?.column !== column) return { column, desc: false };
  return sort.desc ? null : { column, desc: true };
}

function GroupTableHead({
  cols,
  bucketRows,
  p,
  state,
  onSort,
}: {
  cols: TableColumn[];
  bucketRows: TableRow[];
  p: InventoryState;
  state: TablePreference;
  onSort: (colId: string) => void;
}) {
  const bucketIds = bucketRows.map((r) =>
    String(r.props['data-device-id'] || ''),
  );
  const allChecked =
    bucketIds.length > 0 &&
    bucketIds.every((id) => Boolean(p.selectedRows[id]));
  const deviceById = new Map(p.devices.map((d) => [d.id, d]));
  return (
    <thead>
      <tr>
        {cols.map((col, idx) => (
          <th
            key={col.id}
            data-column={col.id}
            className={idx === 0 ? 'inventory-check' : undefined}
          >
            {idx === 0 ? (
              <Checkbox
                aria-label="Selecionar grupo"
                checked={allChecked}
                onChange={(e) => {
                  p.setSelectedRows((old) => {
                    const next = { ...old };
                    for (const id of bucketIds) {
                      if (e.target.checked) {
                        const d = deviceById.get(id);
                        if (d) next[id] = d;
                      } else {
                        delete next[id];
                      }
                    }
                    return next;
                  });
                }}
              />
            ) : (
              <Button className="th-ord" onClick={() => onSort(col.id)}>
                {col.label}
                <span className="ord" aria-hidden="true">
                  {state.sort?.column === col.id &&
                    (state.sort.desc ? '▼' : '▲')}
                </span>
              </Button>
            )}
          </th>
        ))}
      </tr>
    </thead>
  );
}

/**
 * Renders the Equipamentos screen grouped by hierarchy with shared filters, Show menu, and aligned columns.
 */
export function GroupedInventoryView({
  p,
  allColumns,
  defaults,
  filters,
  state,
  change,
  show,
  visibleRows,
}: {
  p: InventoryState;
  allColumns: TableColumn[];
  defaults: string[];
  filters: TableFilter[];
  state: TablePreference;
  change: (next: TablePreference) => void;
  show: TableShowResult;
  visibleRows: TableRow[];
}) {
  const columnsWithoutGroup = useMemo(
    () => allColumns.filter((c) => c.id !== 'group'),
    [allColumns],
  );
  const defaultsWithoutGroup = useMemo(
    () => defaults.filter((id) => id !== 'group'),
    [defaults],
  );
  const displayedColumns = useMemo(() => {
    const fixedFirst = columnsWithoutGroup.filter((c) => c.fixed);
    const chosen = state.columns
      .filter((id) => id !== 'group')
      .map((id) => columnsWithoutGroup.find((c) => c.id === id && !c.fixed))
      .filter((c): c is TableColumn => Boolean(c));
    return [...fixedFirst, ...chosen];
  }, [columnsWithoutGroup, state.columns]);
  const buckets = useMemo(
    () => buildGroupBuckets(visibleRows, p.groups),
    [visibleRows, p.groups],
  );
  return (
    <div className="visao-grupo">
      <TableControls
        columns={columnsWithoutGroup}
        defaults={defaultsWithoutGroup}
        filters={filters}
        state={state}
        change={change}
        showControl={
          <TableShowControl config={INVENTORY_SHOW_CONFIG} show={show} />
        }
      />
      <TableShowFooter show={show} />
      {buckets.length === 0 ? (
        <p className="muted">Nenhum equipamento encontrado</p>
      ) : (
        buckets.map((bucket) => (
          <section key={bucket.key} aria-label={bucket.label}>
            <GroupSectionHeader bucket={bucket} />
            <div className="rolavel">
              <DataTable plain aria-label={bucket.label}>
                <GroupTableHead
                  cols={displayedColumns}
                  bucketRows={bucket.rows}
                  p={p}
                  state={state}
                  onSort={(colId) =>
                    change({ ...state, sort: nextSort(state.sort, colId) })
                  }
                />
                <tbody>
                  {bucket.rows.map((row) => {
                    const cells = rowCells(row);
                    return cloneElement(
                      row,
                      {
                        key: row.key || String(row.props['data-row-id'] || ''),
                      },
                      displayedColumns.map((col) =>
                        cells[col.index] ? (
                          cloneElement(cells[col.index], { key: col.id })
                        ) : (
                          <td key={col.id} />
                        ),
                      ),
                    );
                  })}
                </tbody>
              </DataTable>
            </div>
          </section>
        ))
      )}
    </div>
  );
}
