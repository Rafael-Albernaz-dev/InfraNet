import { useState } from 'react';
import type { Device } from '../equipment/equipment-api';
import type { InventoryState } from './inventory-selection-state';
import {
  columns,
  defaultColumns,
  inventorySortValue,
} from './inventory-columns';
import { inventoryFilters } from './inventory-table-filters';
import { Checkbox } from '../../shared/ui/Checkbox';
import { DataTable } from '../../shared/ui/DataTable';
import { equipmentDisplayState } from '../equipment/equipment-access-state';
import type { useTablePreference } from '../../shared/ui/table-preferences';

export function InventoryTable({
  p,
  preference,
}: {
  p: InventoryState;
  preference?: ReturnType<typeof useTablePreference>;
}) {
  const definitions = columns;
  const [openingId, setOpeningId] = useState('');
  const [wasOpen, setWasOpen] = useState(p.detailOpen);
  if (p.detailOpen !== wasOpen) {
    setWasOpen(p.detailOpen);
    if (!p.detailOpen) setOpeningId('');
  }
  const openDevice = (d: Device) => {
    setOpeningId(d.id);
    p.openDevice(d);
  };
  const setOne = (d: Device, checked: boolean) =>
    p.setSelectedRows((old) => {
      const next = { ...old };
      if (checked) next[d.id] = d;
      else delete next[d.id];
      return next;
    });
  return (
    <div className="inventory-standard">
      {p.total >= 5000 && <p role="status">Limite de 5.000 equipamentos</p>}
      <DataTable
        tableId="equipment"
        preference={preference}
        emptyMessage={emptyInventoryMessage}
        manual
        ready={p.ready}
        defaultColumns={defaultColumns.slice(1)}
        filters={inventoryFilters(p)}
        selection={inventorySelection(p)}
        aria-label="Lista de equipamentos"
      >
        <thead>
          <tr>
            <th className="inventory-check"></th>
            <th data-column="equipment">Equipamento</th>
            {definitions.map((column) => (
              <th key={column.id} data-column={column.id}>
                {column.label}
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {p.devices.map((d) =>
            renderInventoryRow({
              d,
              p,
              opening: openingId === d.id,
              openDevice,
              setOne,
            }),
          )}
          {p.ready && !p.listError && !p.devices.length && (
            <tr>
              <td colSpan={definitions.length + 2}>
                Nenhum equipamento cadastrado
              </td>
            </tr>
          )}
        </tbody>
      </DataTable>
    </div>
  );
}

function renderInventoryRow({
  d,
  p,
  opening,
  openDevice,
  setOne,
}: {
  d: Device;
  p: InventoryState;
  opening: boolean;
  openDevice: (d: Device) => void;
  setOne: (d: Device, checked: boolean) => void;
}) {
  return (
    <tr
      key={d.id}
      data-device-id={d.id}
      data-row-id={d.id}
      data-active={d.active}
      data-pulse={equipmentDisplayState(d, p.displayNow) || '—'}
      data-role={d.role}
      data-group={d.group_id || ''}
      data-model={d.result?.board || d.radio_summary?.model || ''}
      className={opening ? 'click opening' : 'click'}
      tabIndex={0}
      onClick={() => openDevice(d)}
      onKeyDown={(e) => {
        if (e.target !== e.currentTarget) return;
        if (e.key === 'Enter' || e.key === ' ') {
          e.preventDefault();
          openDevice(d);
        }
      }}
    >
      <td className="inventory-check">
        <Checkbox
          aria-label={`Selecionar ${d.name}`}
          checked={Boolean(p.selectedRows[d.id])}
          onChange={(e) => setOne(d, e.target.checked)}
        />
      </td>
      <td>
        {d.name}
        {d.cpe_login?.origin === 'enlace' && (
          <span className="muted"> · criada pelo Enlace</span>
        )}
        {!d.active && <span className="muted"> (inativo)</span>}
        {opening && <span className="state"> · Abrindo…</span>}
      </td>
      {columns.map((column) => (
        <td
          key={column.id}
          data-value={inventorySortValue(column.id, {
            device: d,
            now: p.displayNow,
            credentials: p.credentials,
          })}
        >
          {column.cell({
            device: d,
            now: p.displayNow,
            credentials: p.credentials,
          })}
        </td>
      ))}
    </tr>
  );
}

function emptyInventoryMessage(
  state: import('../../shared/ui/table-model').TablePreference,
  hasRows: boolean,
) {
  if (state.search || Object.values(state.filters).some(Boolean))
    return 'Nenhum equipamento encontrado';
  return hasRows ? 'Nenhum equipamento ativo' : 'Nenhum equipamento cadastrado';
}

function inventorySelection(p: InventoryState) {
  return {
    ids: Object.keys(p.selectedRows),
    change: (ids: string[]) =>
      p.setSelectedRows(
        Object.fromEntries(
          p.devices.filter((d) => ids.includes(d.id)).map((d) => [d.id, d]),
        ),
      ),
  };
}
