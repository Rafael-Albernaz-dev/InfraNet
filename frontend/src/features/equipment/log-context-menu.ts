import type { MouseEvent } from 'react';
import type { LogRow } from '../../platform/wails/presentation';
import { useWorkspace } from '../../shared/workspace-context';

export function useLogMenu(source?: string) {
  const ws = useWorkspace();
  return (row: LogRow) => (event: MouseEvent<HTMLTableRowElement>) => {
    if (!ws?.openNavContextMenu) return;
    event.preventDefault();
    const device =
      row.device ||
      ws.resolveDeviceTarget?.(row.device_id || source || '')?.name ||
      row.device_id ||
      source;
    const logScope = [
      'Log',
      device,
      source !== device ? source : undefined,
      row.last_at || row.at,
      row.category,
      row.event,
    ]
      .filter(Boolean)
      .join(' · ');
    ws.openNavContextMenu(
      { title: 'Linha do log', label: 'Log', route: '', logScope },
      event.clientX,
      event.clientY,
    );
  };
}
