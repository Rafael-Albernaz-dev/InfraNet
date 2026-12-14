import { createElement, type ReactNode } from 'react';
import type {
  PPReadResult,
  PPReadRow,
} from '../../platform/wails/presentation';
import { FieldValue } from '../../shared/format/field-value';
export type Fields = Record<string, string | undefined>;
export type Column = readonly [
  label: string,
  value: string | ((row: Fields) => ReactNode),
];

type SnapshotRow = PPReadRow & { concentrator?: { fields: Fields } };

export function matchingRows(
  result: PPReadResult,
  ...kinds: string[]
): Fields[] {
  return result.rows.flatMap((row: SnapshotRow) => {
    if (!kinds.includes(row.kind) || !row.concentrator) return [];
    return [{ ...row.concentrator.fields, 'row-id': row.row_id }];
  });
}

export function poolRows(result: PPReadResult): Fields[] {
  const counts = matchingRows(result, 'ipv4-used');
  const profiles = matchingRows(result, 'pool-profile');
  return matchingRows(result, 'ipv4-pools').map((row) => ({
    ...row,
    count: counts.find((entry) => entry.name === row.name)?.count,
    profiles: profiles
      .filter((entry) => entry.pool === row.name)
      .map((entry) => entry.name)
      .join(', '),
  }));
}

export function concFields(result: PPReadResult, kind: string): Fields {
  return matchingRows(result, kind)[0] || {};
}

export function value(value?: ReactNode, reason?: string) {
  return createElement(FieldValue, { value, reason });
}

export function flag(raw?: string) {
  if (raw === 'yes' || raw === 'true') return 'Sim';
  if (raw === 'no' || raw === 'false') return 'Não';
  return raw;
}
