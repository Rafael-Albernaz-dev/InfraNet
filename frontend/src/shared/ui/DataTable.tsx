import { cloneElement, useEffect, useMemo, useState } from 'react';
import type { ComponentProps, ReactNode, SetStateAction } from 'react';
import {
  tableModel,
  tableBodyRows,
  filterTableRows,
  sortTableRows,
  rowCells,
  rowID,
} from './table-model';
import type {
  TablePreference,
  TableFilter,
  TableRow,
  TableShowConfig,
} from './table-model';
import { TableShowControl, TableShowFooter } from './table-show';
import { type TableShowResult, useTableShow } from './use-table-show';
import { useTablePreference } from './table-preferences';
import { TableControls, TablePager } from './TableControls';
import { Button } from './Button';
import { buildRowInteractions, useTableHorizontalDrag } from './use-table-pan';
import './table.css';
export type TableService = {
  total: number;
  page: number;
  busy?: boolean;
  change: (state: TablePreference) => void;
  onPage: (page: number) => void;
};
type Props = ComponentProps<'table'> & {
  tableId?: string;
  plain?: boolean;
  defaultColumns?: string[];
  filters?: TableFilter[];
  extra?: ReactNode;
  manual?: boolean;
  ready?: boolean;
  emptyMessage?: (state: TablePreference, hasRows: boolean) => ReactNode;
  service?: TableService;
  preference?: ReturnType<typeof useTablePreference>;
  selection?: { ids: string[]; change: (ids: string[]) => void };
  showConfig?: TableShowConfig;
  externalShow?: TableShowResult;
  onRowSelect?: (id: string) => void;
};
const noFilters: TableFilter[] = [];

export function DataTable(p: Props) {
  const { plain, ...props } = p;
  if (plain) {
    tableBodyRows(p.children);
    return <table {...nativeTableProps(props)} />;
  }
  return <InteractiveTable {...p} />;
}
function useTableController(p: Props) {
  const model = useMemo(() => tableModel(p.children), [p.children]);
  const defaults =
    p.defaultColumns || model.columns.filter((c) => !c.fixed).map((c) => c.id);
  const local = useTablePreference(p.preference ? '' : p.tableId || '', {
    columns: defaults,
    filters: {},
    search: '',
    sort: null,
    manual: [],
    page_size: 50,
  });
  const { state: stored, change, error, loaded } = p.preference || local;
  const state = useMemo(
    () => ({
      ...stored,
      columns: stored.columns.filter((id) =>
        model.columns.some((column) => column.id === id && !column.fixed),
      ),
    }),
    [stored, model.columns],
  );
  useManualOrder(p, model.rows, state, loaded, change);
  const [page, setPage] = useState(1);
  const filters = p.filters || noFilters;
  const serverPaged = Boolean(p.service);
  const baseRows = useMemo(
    () =>
      serverPaged
        ? model.rows
        : filterTableRows(model.rows, model.columns, state, filters),
    [filters, model, serverPaged, state],
  );
  const internalShow = useTableShow(
    p.externalShow ? undefined : p.showConfig,
    baseRows,
  );
  const show = p.externalShow ?? internalShow;
  const rows = useMemo(() => {
    const shown = p.externalShow || p.showConfig ? show.visibleRows : baseRows;
    return serverPaged
      ? shown
      : sortTableRows(model.rows, shown, model.columns, state);
  }, [
    p.externalShow,
    p.showConfig,
    baseRows,
    show.visibleRows,
    serverPaged,
    model,
    state,
  ]);
  useEffect(() => {
    const selected = p.selection;
    if (!selected || p.ready === false) return;
    const ids = new Set(rows.map(rowID));
    const keep = selected.ids.filter((id) => ids.has(id));
    if (keep.length !== selected.ids.length) selected.change(keep);
  }, [p.selection, p.ready, rows]);
  const total = p.service?.total ?? rows.length;
  const pages = Math.max(1, Math.ceil(total / state.page_size));
  const current = Math.min(p.service?.page || page, pages);
  const visible = p.service
    ? rows
    : rows.slice((current - 1) * state.page_size, current * state.page_size);
  const columns = model.columns
    .filter((c) => (c.fixed && c.label !== '') || (c.fixed && c.index === 0))
    .concat(
      state.columns
        .map((id) => model.columns.find((c) => c.id === id && !c.fixed))
        .filter((c) => c !== undefined),
    );
  columns.push(
    ...model.columns.filter((c) => c.fixed && c.label === '' && c.index > 0),
  );
  const update = (next: TablePreference) => {
    setPage(1);
    change(next);
    p.service?.change(next);
  };
  const sort = (column: string) =>
    update({ ...state, sort: nextTableSort(state.sort, column) });
  return {
    model,
    defaults,
    state,
    change,
    error,
    rows,
    show,
    total,
    pages,
    current,
    visible,
    columns,
    update,
    sort,
    setPage,
  };
}
function useManualOrder(
  p: Props,
  rows: TableRow[],
  state: TablePreference,
  loaded: boolean,
  change: (p: SetStateAction<TablePreference>) => void,
) {
  const enabled = p.manual && p.ready !== false && loaded;
  const manual = state.manual;
  const next = useMemo(
    () => (enabled ? reconcileManualOrder(rows, manual) : manual),
    [enabled, rows, manual],
  );
  useEffect(() => {
    if (next !== manual) change((current) => ({ ...current, manual: next }));
  }, [next, manual, change]);
}

function reconcileManualOrder(rows: TableRow[], manual: string[]) {
  const ids = rows.map(rowID);
  const present = new Set(ids);
  const ordered = new Set(manual);
  const next = manual
    .filter((id) => present.has(id))
    .concat(ids.filter((id) => !ordered.has(id)));
  return next.length === manual.length &&
    next.every((id, i) => id === manual[i])
    ? manual
    : next;
}

function nextTableSort(
  sort: TablePreference['sort'],
  column: string,
): TablePreference['sort'] {
  if (sort?.column !== column) return { column, desc: false };
  return sort.desc ? null : { column, desc: true };
}
type Controller = ReturnType<typeof useTableController>;
function InteractiveTable(p: Props) {
  const c = useTableController(p);
  const [selectedRowId, setSelectedRowId] = useState('');
  const selectRow = (id: string) => {
    setSelectedRowId(id);
    p.onRowSelect?.(id);
  };
  const drag = useTableHorizontalDrag();
  const {
    model,
    defaults,
    state,
    change,
    error,
    total,
    pages,
    current,
    visible,
    columns,
    update,
    setPage,
    show,
  } = c;
  const display = nativeTableProps(p);
  return (
    <div
      role="group"
      aria-label={
        p['aria-label'] ||
        `Tabela de ${model.columns.find((column) => column.label)?.label || 'dados'}`
      }
    >
      <TableControls
        columns={model.columns}
        defaults={defaults}
        filters={p.filters || []}
        state={state}
        change={update}
        extra={p.extra}
        showControl={
          p.showConfig ? (
            <TableShowControl config={p.showConfig} show={show} />
          ) : undefined
        }
      />
      <TableOrder p={p} c={c} />
      {error && <p role="status">{error}</p>}
      <div
        className="rolavel"
        onMouseDown={drag.onMouseDown}
        onContextMenu={(e) => e.preventDefault()}
      >
        <table {...display}>
          <TableHead p={p} c={c} />
          <tbody>
            {visible.map((r, i) =>
              renderRow({
                p,
                row: r,
                index: i,
                columns,
                state,
                change,
                all: model.rows,
                selectedRowId,
                onSelectRow: selectRow,
                consumeSuppressedClick: drag.consumeSuppressedClick,
              }),
            )}
            <EmptyTableRows p={p} c={c} />
          </tbody>
        </table>
      </div>
      {(p.showConfig || p.externalShow) && <TableShowFooter show={show} />}
      <TablePager
        page={current}
        pages={pages}
        total={total}
        size={state.page_size}
        onPage={p.service?.onPage || setPage}
        disabled={p.service?.busy || p.ready === false}
        resize={(size) => update({ ...state, page_size: size })}
      />
    </div>
  );
}
function selectionHeader(p: Props, rows: TableRow[], index: number) {
  if (!p.selection || index !== 0) return null;
  const ids = rows.map(rowID);
  return (
    <input
      type="checkbox"
      aria-label="Selecionar todos"
      checked={
        ids.length > 0 && ids.every((id) => p.selection?.ids.includes(id))
      }
      onChange={(e) => p.selection?.change(e.target.checked ? ids : [])}
    />
  );
}
type RowProps = {
  p: Props;
  row: TableRow;
  index: number;
  columns: ReturnType<typeof tableModel>['columns'];
  state: TablePreference;
  change: (p: TablePreference) => void;
  all: TableRow[];
  selectedRowId: string;
  onSelectRow: (id: string) => void;
  consumeSuppressedClick: () => boolean;
};
function renderRow({
  p,
  row,
  index,
  columns,
  state,
  change,
  all,
  selectedRowId,
  onSelectRow,
  consumeSuppressedClick,
}: RowProps) {
  const id = rowID(row, index),
    cells = rowCells(row);
  const manual = p.manual && !state.sort;
  const move = (target: string) => {
    const ids = all.map(rowID);
    const order = state.manual
      .filter((i) => ids.includes(i))
      .concat(ids.filter((i) => !state.manual.includes(i)))
      .filter((i) => i !== id);
    const at = target === 'top' ? 0 : order.length;
    order.splice(at, 0, id);
    change({ ...state, manual: order });
  };
  const interactions = buildRowInteractions({
    id,
    selected: selectedRowId === id,
    className: row.props.className,
    onOpen: row.props.onClick,
    onDoubleClick: row.props.onDoubleClick,
    onKeyDown: row.props.onKeyDown,
    onContextMenu: row.props.onContextMenu,
    onSelect: onSelectRow,
    consumeSuppressedClick,
  });
  return cloneElement(
    row,
    {
      key: id,
      ...interactions,
      draggable: manual,
      onDragStart: manual
        ? (e) => {
            e.dataTransfer.setData('text/plain', id);
          }
        : undefined,
      onDragOver: manual ? (e) => e.preventDefault() : undefined,
      onDrop: manual
        ? (e) => {
            e.preventDefault();
            const source = e.dataTransfer.getData('text/plain');
            const ids = all.map(rowID);
            if (!ids.includes(source) || source === id) return;
            const order = state.manual
              .filter((i) => ids.includes(i))
              .concat(ids.filter((i) => !state.manual.includes(i)))
              .filter((i) => i !== source);
            order.splice(order.indexOf(id), 0, source);
            change({ ...state, manual: order });
          }
        : undefined,
    },
    <>
      {manual && (
        <td className="drag" title="Arrastar para reordenar">
          ⠿
        </td>
      )}
      {columns.map((c) =>
        cells[c.index] ? (
          cloneElement(cells[c.index], { key: c.id })
        ) : (
          <td key={c.id} />
        ),
      )}
      {manual && (
        <td className="lin-menu" onClick={(e) => e.stopPropagation()}>
          <Button
            className="lin-btn"
            aria-label="Mover para o topo"
            onClick={() => move('top')}
          >
            ⤒
          </Button>
          <Button
            className="lin-btn"
            aria-label="Mover para o fim"
            onClick={() => move('end')}
          >
            ⤓
          </Button>
        </td>
      )}
    </>,
  );
}

function TableOrder({ p, c }: { p: Props; c: Controller }) {
  const { state, model, update } = c;
  if (!state.sort && !p.manual) return null;
  return (
    <div className="ord-linha">
      <span className="ord-info">
        {state.sort
          ? `Ordenado por ${model.columns.find((column) => column.id === state.sort?.column)?.label} ${state.sort.desc ? '▼' : '▲'}`
          : 'Ordem manual: arraste ⠿ ou use ⤒ ⤓. Clique no título de uma coluna para ordenar por ela.'}
      </span>
      {state.sort && (
        <Button onClick={() => update({ ...state, sort: null })}>
          {p.manual ? 'Voltar à ordem manual' : 'Tirar ordenação'}
        </Button>
      )}
    </div>
  );
}
function tableSortDirection(state: TablePreference, id: string) {
  if (state.sort?.column !== id) return 'none';
  return state.sort.desc ? 'descending' : 'ascending';
}
function TableHead({ p, c }: { p: Props; c: Controller }) {
  const { state, columns, sort, rows } = c;
  return (
    <thead>
      <tr>
        {p.manual && !state.sort && (
          <th className="drag" aria-label="Arrastar" />
        )}
        {columns.map((column) => (
          <th
            data-column={column.id}
            className={column.className}
            key={column.id}
            title={column.title}
            aria-sort={tableSortDirection(state, column.id)}
          >
            {column.label ? (
              <Button className="th-ord" onClick={() => sort(column.id)}>
                {column.label}
                <span className="ord" aria-hidden="true">
                  {state.sort?.column === column.id &&
                    (state.sort.desc ? '▼' : '▲')}
                </span>
              </Button>
            ) : (
              selectionHeader(p, rows, column.index)
            )}
          </th>
        ))}
        {p.manual && !state.sort && (
          <th className="lin-menu" aria-label="Mover" />
        )}
      </tr>
    </thead>
  );
}

const controlProps = new Set([
  'tableId',
  'plain',
  'defaultColumns',
  'filters',
  'extra',
  'manual',
  'service',
  'preference',
  'selection',
  'onRowSelect',
  'ready',
  'emptyMessage',
  'showConfig',
  'externalShow',
]);
function nativeTableProps(p: Props): ComponentProps<'table'> {
  return Object.fromEntries(
    Object.entries(p).filter(([key]) => !controlProps.has(key)),
  );
}

function EmptyTableRows({ p, c }: { p: Props; c: Controller }) {
  if (c.visible.length || p.service?.busy || p.ready === false) return null;
  let content: ReactNode = 'Nada encontrado';
  if (p.emptyMessage)
    content = p.emptyMessage(c.state, c.model.rows.length > 0);
  else if (c.model.empty) content = rowCells(c.model.empty)[0]?.props.children;
  return (
    <tr>
      <td colSpan={c.columns.length + 2}>{content}</td>
    </tr>
  );
}
