import type { ReactNode } from 'react';
import { useConcentratorTime } from './concentrator-time';
import type { PPReadResult } from '../../platform/wails/presentation';
import { value, type Column, type Fields } from './concentrator-fields';
import { DataBlock } from '../../shared/ui/DataBlock';
import { DataTable } from '../../shared/ui/DataTable';
import { KeyValues } from '../../shared/ui/KeyValues';

export function ConcBlock({
  title,
  result,
  children,
}: {
  title: string;
  result: PPReadResult;
  children: ReactNode;
}) {
  const displayedAt = useConcentratorTime();
  const elapsed = Math.max(
    0,
    Math.floor((displayedAt - Date.parse(result.ended_at)) / 1000),
  );
  const age = Number.isFinite(elapsed) ? `há ${elapsed} s` : '';
  return (
    <DataBlock
      title={title}
      source="SSH"
      age={age}
      data={{ state: 'ready', content: children }}
    />
  );
}

export function ConcSummary({
  fields,
  columns,
}: {
  fields: Fields;
  columns: readonly Column[];
}) {
  return (
    <KeyValues
      rows={columns.map(([label, read]) => [label, cell(read, fields)])}
    />
  );
}

function cell(read: Column[1], row: Fields) {
  return typeof read === 'string' ? value(row[read]) : read(row);
}

export function ConcTable({
  title,
  columns,
  rows,
  disabledRows,
  hiddenColumns,
}: {
  title: string;
  columns: readonly Column[];
  rows: Fields[];
  disabledRows?: boolean;
  hiddenColumns?: string[];
}) {
  return (
    <DataTable
      className="tbl"
      aria-label={title}
      defaultColumns={
        hiddenColumns &&
        columns.flatMap(([label], i) =>
          hiddenColumns.includes(label)
            ? []
            : [`column-${i + Number(Boolean(disabledRows))}`],
        )
      }
    >
      <thead>
        <tr>
          {disabledRows && <th aria-label="Flag" />}
          {columns.map(([label]) => (
            <th key={label}>{label}</th>
          ))}
        </tr>
      </thead>
      <tbody>
        {rows.map((row, index) => (
          <tr
            key={row['row-id'] || index}
            data-inativa={
              disabledRows && row.disabled === 'yes' ? '' : undefined
            }
          >
            {disabledRows && <td>{row.disabled === 'yes' ? 'X' : ''}</td>}
            {columns.map(([label, read]) => (
              <td key={label}>{cell(read, row)}</td>
            ))}
          </tr>
        ))}
      </tbody>
    </DataTable>
  );
}
