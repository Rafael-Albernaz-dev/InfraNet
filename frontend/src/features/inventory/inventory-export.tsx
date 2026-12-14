import { useState } from 'react';
import { inventoryExportAPI } from '../../platform/wails/inventory';
import { Button } from '../../shared/ui/Button';
import { columnById } from './inventory-columns';

function visibleInventoryCSV(root: HTMLElement | null) {
  const tables = Array.from(
    root?.querySelectorAll<HTMLTableElement>('.inventory-standard table') || [],
  ).filter((table) => !table.closest('[hidden]'));
  const head = Array.from(tables[0]?.tHead?.rows[0]?.cells || []);
  const columnIndexes = head.flatMap((cell, index) => {
    const id = cell.dataset.column || '';
    return id === 'equipment' || (id !== 'credential' && columnById(id))
      ? [{ id, index }]
      : [];
  });
  const rows = tables.flatMap((table) =>
    Array.from(
      table.querySelectorAll<HTMLTableRowElement>('tbody tr[data-device-id]'),
    )
      .filter((row) => !row.closest('[hidden]'))
      .map((row) =>
        columnIndexes.map(
          ({ index }) => row.cells[index]?.textContent?.trim() || '',
        ),
      ),
  );
  return { columns: columnIndexes.map(({ id }) => id), rows };
}

export function InventoryExportButton({
  profile,
  activation,
  disabled,
}: {
  profile: string;
  activation: string;
  disabled: boolean;
}) {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const start = async (root: HTMLElement | null) => {
    const { columns, rows } = visibleInventoryCSV(root);
    setError('');
    if (!rows.length || !columns.length) {
      setError('Nenhum equipamento visível para exportar.');
      return;
    }
    setBusy(true);
    try {
      const result = await inventoryExportAPI.save(
        profile,
        activation,
        columns,
        rows,
      );
      if (!['OK', 'EXPORT_CANCELLED'].includes(result))
        setError('Não foi possível exportar o inventário.');
    } catch {
      setError('Não foi possível exportar o inventário.');
    } finally {
      setBusy(false);
    }
  };
  return (
    <>
      <Button
        disabled={disabled || busy}
        onClick={(event) => void start(event.currentTarget.closest('section'))}
      >
        Exportar inventário
      </Button>
      {error && <span role="alert">{error}</span>}
    </>
  );
}
