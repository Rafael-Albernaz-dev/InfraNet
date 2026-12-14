import type { PPReadResult } from '../../platform/wails/presentation';
import { RadioCodes } from '../equipment/radio-contract';
import { DataBlock } from '../../shared/ui/DataBlock';
import { ConcBlock, ConcTable } from './concentrator-blocks';
import { matchingRows, type Column } from './concentrator-fields';

export function InventoryTable({
  result,
  kind,
  title,
  columns,
  empty,
  hiddenColumns,
}: {
  result: PPReadResult;
  kind: string;
  title: string;
  columns: readonly Column[];
  empty?: string;
  hiddenColumns?: string[];
}) {
  const rows = matchingRows(result, kind);
  const state = result.availability?.[kind];
  if (state)
    return (
      <DataBlock
        title={title}
        source="SSH"
        data={
          state === RadioCodes.UNSUPPORTED
            ? { state: 'not-supported', resource: title }
            : {
                state: 'empty',
                message: `O equipamento não retornou esta leitura (${state}).`,
              }
        }
      />
    );
  if (!rows.length)
    return (
      <DataBlock
        title={title}
        source="SSH"
        data={{ state: 'empty', message: empty || 'Nenhum registro.' }}
      />
    );
  return (
    <ConcBlock title={title} result={result}>
      <ConcTable
        title={title}
        rows={rows}
        columns={columns}
        hiddenColumns={hiddenColumns}
      />
    </ConcBlock>
  );
}
