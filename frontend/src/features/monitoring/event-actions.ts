import type { KeyboardEvent, MouseEvent } from 'react';
import type { EventRow } from '../../platform/wails/events';
import {
  eventRoute,
  type EventDestination,
} from '../../shared/event-navigation';
import {
  contextMenuPoint,
  isContextMenuKey,
} from '../../shared/ui/context-menu-utils';
import type { useWorkspace } from '../../shared/workspace-context';
import { eventTitle, eventTimestamp, eventWhenText } from './events-format';

const LOG_RETENTION_MS = 90 * 24 * 60 * 60 * 1000;

export function eventDestination(row: EventRow): EventDestination {
  return {
    id: row.event_id ?? '',
    deviceId: row.device_id || undefined,
    label: `${eventTitle(row)}${row.subject ? ` ${row.subject}` : ''} · ${eventWhenText(row)}`,
  };
}

export function eventLogUnavailable(row: EventRow, now = Date.now()): string {
  if (!row.device_id) return 'Evento da rede, sem equipamento.';
  if (now - Date.parse(eventTimestamp(row)) > LOG_RETENTION_MS)
    return 'As linhas já saíram (90 dias)';
  if (!row.log_available) return 'O log deste equipamento não é lido.';
  return '';
}

export type EventMenuTarget = {
  row: EventRow;
  x: number;
  y: number;
  restoreFocus: HTMLElement | null;
};

export function eventRowActions(
  row: EventRow,
  ws: ReturnType<typeof useWorkspace>,
  menu: (target: EventMenuTarget) => void,
) {
  const event = eventDestination(row);
  const route = eventRoute(event);
  if (!event.id || !ws) return {};
  const open = () => ws.openRoute?.(route);
  const background = () => ws.openInNewTab(route, event.label, false);
  const showMenu = (origin: HTMLElement, x: number, y: number) =>
    menu({ row, x, y, restoreFocus: origin });
  return {
    tabIndex: 0,
    onDoubleClick: (e: MouseEvent) => {
      if (
        !e.ctrlKey &&
        !e.metaKey &&
        !(e.target as HTMLElement).closest('button,a')
      )
        open();
    },
    onMouseDown: (e: MouseEvent) => {
      if (e.button === 1) e.preventDefault();
    },
    onClick: (e: MouseEvent) => {
      if (e.ctrlKey || e.metaKey) background();
    },
    onAuxClick: (e: MouseEvent) => {
      if (e.button === 1) background();
    },
    onContextMenu: (e: MouseEvent) => {
      e.preventDefault();
      showMenu(e.currentTarget as HTMLElement, e.clientX, e.clientY);
    },
    onKeyDown: (e: KeyboardEvent) => {
      if (e.target !== e.currentTarget) return;
      if (e.key === 'Enter') open();
      if (isContextMenuKey(e)) {
        e.preventDefault();
        const origin = e.currentTarget as HTMLElement;
        const point = contextMenuPoint(origin);
        showMenu(origin, point.x, point.y);
      }
    },
  };
}
