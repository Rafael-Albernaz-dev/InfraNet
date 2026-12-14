import { Fragment, isValidElement } from 'react';
import type { ReactNode } from 'react';

type Row = [label: string, value: ReactNode, action?: ReactNode];

function valueText(value: ReactNode): string {
  if (typeof value === 'string' || typeof value === 'number')
    return String(value);
  if (Array.isArray(value)) return value.map(valueText).join('');
  if (isValidElement<{ children?: ReactNode }>(value))
    return valueText(value.props.children);
  return '';
}

export function KeyValues({
  rows,
  compact = false,
}: {
  rows: Row[];
  compact?: boolean;
}) {
  return (
    <dl
      className="kv"
      data-dense={rows.length > 8 || undefined}
      data-compact={compact || undefined}
    >
      {rows.map(([label, value, action]) => {
        const content = value ?? 'Não informado nesta leitura';
        return (
          <Fragment key={label}>
            <dt title={label}>{label}</dt>
            {action ? (
              <dd className="kv-with-action">
                <span
                  className="kv-value"
                  title={valueText(content) || undefined}
                >
                  {content}
                </span>
                <span className="kv-action">{action}</span>
              </dd>
            ) : (
              <dd title={valueText(content) || undefined}>{content}</dd>
            )}
          </Fragment>
        );
      })}
    </dl>
  );
}
