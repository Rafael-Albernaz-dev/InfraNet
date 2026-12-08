import { cloneElement } from 'react';
import { Button } from './Button';
import {
  rowCells,
  rowID,
  type TableColumn,
  type TablePreference,
  type TableRow,
} from './table-model';
import { buildRowInteractions } from './use-table-pan';

type RowProps = {
  manual?: boolean;
  row: TableRow;
  index: number;
  columns: TableColumn[];
  state: TablePreference;
  change: (p: TablePreference) => void;
  all: TableRow[];
  selectedRowId: string;
  onSelectRow: (id: string) => void;
  consumeSuppressedClick: () => boolean;
};
export function renderTableRow({
  manual: manualMode,
  row,
  index,
  columns,
  state,
  change,
  all,
  selectedRowId,
  onSelectRow,
  consumeSuppressedClick,
}: RowProps) {
  const id = rowID(row, index),
    cells = rowCells(row);
  const manual = manualMode && !state.sort;
  const move = (target: string) => {
    const ids = all.map(rowID);
    const order = state.manual
      .filter((i) => ids.includes(i))
      .concat(ids.filter((i) => !state.manual.includes(i)))
      .filter((i) => i !== id);
    const at = target === 'top' ? 0 : order.length;
    order.splice(at, 0, id);
    change({ ...state, manual: order });
  };
  const interactions = buildRowInteractions({
    id,
    selected: selectedRowId === id,
    className: row.props.className,
    onOpen: row.props.onClick,
    onDoubleClick: row.props.onDoubleClick,
    onKeyDown: row.props.onKeyDown,
    onContextMenu: row.props.onContextMenu,
    onSelect: onSelectRow,
    consumeSuppressedClick,
  });
  return cloneElement(
    row,
    {
      key: id,
      ...interactions,
      draggable: manual,
      onDragStart: manual
        ? (e) => {
            e.dataTransfer.setData('text/plain', id);
          }
        : undefined,
      onDragOver: manual ? (e) => e.preventDefault() : undefined,
      onDrop: manual
        ? (e) => {
            e.preventDefault();
            const source = e.dataTransfer.getData('text/plain');
            const ids = all.map(rowID);
            if (!ids.includes(source) || source === id) return;
            const order = state.manual
              .filter((i) => ids.includes(i))
              .concat(ids.filter((i) => !state.manual.includes(i)))
              .filter((i) => i !== source);
            order.splice(order.indexOf(id), 0, source);
            change({ ...state, manual: order });
          }
        : undefined,
    },
    <>
      {manual && (
        <td className="drag" title="Arrastar para reordenar">
          ⠿
        </td>
      )}
      {columns.map((c) =>
        cells[c.index] ? (
          cloneElement(cells[c.index], { key: c.id })
        ) : (
          <td key={c.id} />
        ),
      )}
      {manual && (
        <td className="lin-menu" onClick={(e) => e.stopPropagation()}>
          <Button
            className="lin-btn"
            aria-label="Mover para o topo"
            onClick={() => move('top')}
          >
            ⤒
          </Button>
          <Button
            className="lin-btn"
            aria-label="Mover para o fim"
            onClick={() => move('end')}
          >
            ⤓
          </Button>
        </td>
      )}
    </>,
  );
}
