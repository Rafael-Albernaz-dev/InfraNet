import { useRef } from 'react';
import type { TableColumn, TableFilter, TablePreference } from './table-model';
import { Button } from './Button';
import { Select } from './Select';
import { Checkbox } from './Checkbox';
import { Popover } from './Popover';
type Props = {
  columns: TableColumn[];
  defaults: string[];
  filters: TableFilter[];
  state: TablePreference;
  change: (p: TablePreference) => void;
  extra?: React.ReactNode;
  toolbarEnd?: React.ReactNode;
  showControl?: React.ReactNode;
};
function ColumnChoice({ p, column }: { p: Props; column: TableColumn }) {
  const ids = p.state.columns;
  const at = ids.indexOf(column.id);
  const move = (offset: number) => {
    const next = ids.slice();
    [next[at], next[at + offset]] = [next[at + offset], next[at]];
    p.change({ ...p.state, columns: next });
  };
  return (
    <div className="col-item">
      <label>
        <Checkbox
          checked={at >= 0}
          onChange={(e) =>
            p.change({
              ...p.state,
              columns: e.target.checked
                ? [...ids, column.id]
                : ids.filter((id) => id !== column.id),
            })
          }
        />
        {column.label}
      </label>
      {at >= 0 && (
        <>
          <Button
            aria-label={`Subir ${column.label}`}
            disabled={at === 0}
            onClick={() => move(-1)}
          >
            ↑
          </Button>
          <Button
            aria-label={`Descer ${column.label}`}
            disabled={at === ids.length - 1}
            onClick={() => move(1)}
          >
            ↓
          </Button>
        </>
      )}
    </div>
  );
}
function MultipleFilter({
  filter,
  value,
  onChange,
}: {
  filter: TableFilter;
  value: string;
  onChange: (value: string) => void;
}) {
  const selected = new Set(value.split(',').filter(Boolean));
  return (
    <Popover label={`${filter.label}: ${selected.size || 'todos'}`}>
      {filter.options.map((option) => (
        <label className="col-item" key={option.value}>
          <Checkbox
            checked={selected.has(option.value)}
            onChange={(event) => {
              if (event.target.checked) selected.add(option.value);
              else selected.delete(option.value);
              onChange([...selected].join(','));
            }}
          />
          {option.label}
        </label>
      ))}
      <Button onClick={() => onChange('')}>Todos os grupos</Button>
    </Popover>
  );
}
function TableColumns(p: Props) {
  const optional = p.columns.filter((c) => !c.fixed);
  const ordered = p.state.columns
    .map((id) => optional.find((c) => c.id === id))
    .filter((c) => c !== undefined);
  return (
    <Popover label="Colunas">
      <div className="col-item muted">
        {p.columns
          .filter((c) => c.fixed && c.label)
          .map((c) => c.label)
          .join(', ')}{' '}
        sempre aparece
      </div>
      {ordered
        .concat(optional.filter((c) => !p.state.columns.includes(c.id)))
        .map((column) => (
          <ColumnChoice key={column.id} p={p} column={column} />
        ))}
      <Button onClick={() => p.change({ ...p.state, columns: p.defaults })}>
        Restaurar padrão
      </Button>
      <div className="col-item muted">
        Colunas, filtros, ordem e linhas por página ficam salvos para esta
        empresa.
      </div>
    </Popover>
  );
}
export function TableControls(p: Props) {
  const search = useRef<HTMLInputElement>(null);
  const visible = p.filters.filter((f) => !f.hidden);
  const hasFilter = visible.some((f) => Boolean(p.state.filters[f.id]));
  const clearFilters = () => {
    const visibleIds = new Set(visible.map((f) => f.id));
    const kept = Object.fromEntries(
      Object.entries(p.state.filters).filter(([id]) => !visibleIds.has(id)),
    );
    p.change({ ...p.state, search: '', filters: kept });
    search.current?.focus();
  };
  return (
    <div className="tb-tools">
      <input
        className="tb-busca"
        ref={search}
        aria-label="Buscar em todas as colunas"
        placeholder="Buscar em todas as colunas"
        value={p.state.search}
        maxLength={160}
        onChange={(e) => p.change({ ...p.state, search: e.target.value })}
      />
      {visible
        .filter((f) => !f.checkbox)
        .map((f) =>
          f.multiple ? (
            <MultipleFilter
              key={f.id}
              filter={f}
              value={p.state.filters[f.id] || ''}
              onChange={(value) =>
                p.change({
                  ...p.state,
                  filters: { ...p.state.filters, [f.id]: value },
                })
              }
            />
          ) : (
            <Select
              key={f.id}
              aria-label={f.label}
              value={p.state.filters[f.id] || ''}
              onChange={(e) =>
                p.change({
                  ...p.state,
                  filters: { ...p.state.filters, [f.id]: e.target.value },
                })
              }
            >
              <option value="">{f.label}: todos</option>
              {f.options.map((o) => (
                <option key={o.value} value={o.value}>
                  {o.label}
                </option>
              ))}
            </Select>
          ),
        )}
      {p.extra}
      {visible
        .filter((f) => f.checkbox)
        .map((f) => (
          <label key={f.id}>
            <Checkbox
              checked={!!p.state.filters[f.id]}
              onChange={(e) =>
                p.change({
                  ...p.state,
                  filters: {
                    ...p.state.filters,
                    [f.id]: e.target.checked ? f.options[0].value : '',
                  },
                })
              }
            />
            {f.label}
          </label>
        ))}
      {(p.state.search || hasFilter) && (
        <Button onClick={clearFilters}>Limpar filtros</Button>
      )}
      <div className="tb-tools-end">
        {p.showControl}
        <TableColumns {...p} />
        {p.toolbarEnd}
      </div>
    </div>
  );
}
