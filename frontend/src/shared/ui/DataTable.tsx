import { useCallback, useEffect, useMemo, useState } from 'react';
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
import { TableControls } from './TableControls';
import { TablePager } from './Pager';
import { Button } from './Button';
import { useTableHorizontalDrag } from './use-table-pan';
import { renderTableRow } from './table-render-row';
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
  initialPageSize?: 25 | 50 | 100 | 200;
  defaultColumns?: string[];
  filters?: TableFilter[];
  extra?: ReactNode;
  toolbarEnd?: ReactNode;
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
    page_size: p.initialPageSize ?? 50,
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
  const { visible, columns } = useTableViewport(
    rows,
    state,
    model.columns,
    current,
    serverPaged,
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
function useTableViewport(
  rows: TableRow[],
  state: TablePreference,
  catalog: ReturnType<typeof tableModel>['columns'],
  current: number,
  serverPaged: boolean,
) {
  const visible = useMemo(
    () =>
      serverPaged
        ? rows
        : rows.slice(
            (current - 1) * state.page_size,
            current * state.page_size,
          ),
    [serverPaged, rows, current, state.page_size],
  );
  const columns = useMemo(
    () => visibleTableColumns(catalog, state.columns),
    [catalog, state.columns],
  );
  return { visible, columns };
}

function visibleTableColumns(
  columns: ReturnType<typeof tableModel>['columns'],
  visible: string[],
) {
  return columns
    .filter(
      (column) => column.fixed && (column.label !== '' || column.index === 0),
    )
    .concat(
      visible
        .map((id) =>
          columns.find((column) => column.id === id && !column.fixed),
        )
        .filter((column) => column !== undefined),
      columns.filter(
        (column) => column.fixed && column.label === '' && column.index > 0,
      ),
    );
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
  const { onRowSelect, manual } = p;
  const selectRow = useCallback(
    (id: string) => {
      setSelectedRowId(id);
      onRowSelect?.(id);
    },
    [onRowSelect],
  );
  const drag = useTableHorizontalDrag();
  const {
    model,
    defaults,
    state,
    error,
    total,
    pages,
    current,
    update,
    setPage,
    show,
  } = c;
  const renderedRows = useRenderedRows(
    c,
    manual,
    selectedRowId,
    selectRow,
    drag.consumeSuppressedClick,
  );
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
        toolbarEnd={p.toolbarEnd}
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
            {renderedRows}
            <EmptyTableRows p={p} c={c} />
          </tbody>
        </table>
      </div>
      <TablePager
        page={current}
        pages={pages}
        total={total}
        size={state.page_size}
        onPage={p.service?.onPage || setPage}
        disabled={p.service?.busy || p.ready === false}
        resize={(size) => update({ ...state, page_size: size })}
      />
      {(p.showConfig || p.externalShow) && <TableShowFooter show={show} />}
    </div>
  );
}
function useRenderedRows(
  c: Controller,
  manual: Props['manual'],
  selectedRowId: string,
  selectRow: (id: string) => void,
  consumeSuppressedClick: () => boolean,
) {
  const {
    visible,
    columns,
    state,
    change,
    model: { rows: all },
  } = c;
  return useMemo(
    () =>
      visible.map((row, index) =>
        renderTableRow({
          manual,
          row,
          index,
          columns,
          state,
          change,
          all,
          selectedRowId,
          onSelectRow: selectRow,
          consumeSuppressedClick,
        }),
      ),
    [
      manual,
      visible,
      columns,
      state,
      change,
      all,
      selectedRowId,
      selectRow,
      consumeSuppressedClick,
    ],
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
  'initialPageSize',
  'defaultColumns',
  'filters',
  'extra',
  'toolbarEnd',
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
