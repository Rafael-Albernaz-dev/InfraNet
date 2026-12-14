import { Button } from './Button';
import { Select } from './Select';

export function Pager({
  page,
  total,
  first,
  next,
  hasNext = total !== undefined && page < total,
}: {
  page: number;
  total?: number;
  first: () => void;
  next: () => void;
  hasNext?: boolean;
}) {
  return (
    <div className="pager">
      <Button disabled={page <= 1} onClick={first}>
        Início
      </Button>
      <span>
        Página {page}
        {total ? ` de ${total}` : ''}
      </span>
      <Button disabled={!hasNext} onClick={next}>
        Próxima
      </Button>
    </div>
  );
}

export function TablePager(p: {
  page: number;
  pages: number;
  total: number;
  size: number;
  onPage: (page: number) => void;
  resize: (size: number) => void;
  disabled?: boolean;
}) {
  if (p.total <= 25)
    return p.disabled ? null : (
      <div className="pager">
        <TableRowCount total={p.total} />
      </div>
    );
  return (
    <div className="pager">
      <Button disabled={p.disabled || p.page <= 1} onClick={() => p.onPage(1)}>
        Início
      </Button>
      <Button
        disabled={p.disabled || p.page <= 1}
        onClick={() => p.onPage(p.page - 1)}
      >
        Anterior
      </Button>
      <span>
        Página {p.page} de {p.pages}
      </span>
      <Button
        disabled={p.disabled || p.page >= p.pages}
        onClick={() => p.onPage(p.page + 1)}
      >
        Próxima
      </Button>
      {!p.disabled && <TableRowCount total={p.total} />}
      <label className="tam">
        Linhas por página{' '}
        <Select
          aria-label="Linhas por página"
          value={p.size}
          onChange={(e) => p.resize(Number(e.target.value))}
        >
          {[25, 50, 100, 200].map((n) => (
            <option key={n} value={n}>
              {n}
            </option>
          ))}
        </Select>
      </label>
    </div>
  );
}

function TableRowCount({ total }: { total: number }) {
  return (
    <span
      className="muted table-row-count"
      role="status"
      aria-label={`${total} resultados`}
    >
      {total} {total === 1 ? 'linha' : 'linhas'}
    </span>
  );
}
