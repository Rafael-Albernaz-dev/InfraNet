import { Button } from './Button';
import { Checkbox } from './Checkbox';
import { Popover } from './Popover';
import type { TableShowConfig } from './table-model';
import type { TableShowResult } from './use-table-show';

/**
 * Dropdown button and checklist menu for filtering row noise categories ("Mostrar").
 */
export function TableShowControl({
  config,
  show,
}: {
  config: TableShowConfig;
  show: TableShowResult;
}) {
  const n = show.hiddenTypesCount;
  const trigger =
    n > 0 ? `Mostrar · ${n} ${n === 1 ? 'oculto' : 'ocultos'} ▾` : 'Mostrar ▾';
  return (
    <Popover
      label="Mostrar"
      triggerLabel={trigger}
      buttonClassName={n > 0 ? 'most-on' : undefined}
      menuClassName={
        config.density === 'compact' ? 'most1210 most-compact' : 'most1210'
      }
    >
      {(close) => (
        <>
          {config.items.map((item) => (
            <div key={item.id} className="col-item">
              <label>
                <Checkbox
                  checked={show.shownMap[item.id] !== false}
                  onChange={(e) => show.setItemShown(item.id, e.target.checked)}
                />{' '}
                {item.label}
              </label>{' '}
              <span className="muted">{show.counts[item.id] ?? 0}</span>
              {item.note && (
                <small className="muted most-nota">{item.note}</small>
              )}
            </div>
          ))}
          <hr />
          <div className="most-actions">
            <Button
              onClick={() => {
                show.showAll();
                close();
              }}
            >
              Mostrar tudo
            </Button>
            <Button
              onClick={() => {
                show.resetDefaults();
                close();
              }}
            >
              Voltar ao padrão
            </Button>
          </div>
        </>
      )}
    </Popover>
  );
}

/**
 * Footer line displayed beneath a table when one or more rows are hidden by "Mostrar".
 */
export function TableShowFooter({ show }: { show: TableShowResult }) {
  if (show.hiddenRowsCount <= 0) return null;
  const rowsLabel =
    show.hiddenRowsCount === 1
      ? '1 linha oculta pelo Mostrar:'
      : `${show.hiddenRowsCount} linhas ocultas pelo Mostrar:`;
  return (
    <p className="muted most-rod">
      {rowsLabel}{' '}
      {show.hiddenReasons.map((r) => `${r.label} (${r.count})`).join(', ')}.{' '}
      <Button className="link-control" onClick={show.showAll}>
        Mostrar tudo
      </Button>
    </p>
  );
}
