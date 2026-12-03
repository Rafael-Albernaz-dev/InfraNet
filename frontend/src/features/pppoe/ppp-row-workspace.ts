import type { MouseEvent } from 'react';
import type { PPPEntry } from '../../platform/wails/presentation';
import {
  sessionRoute,
  type WorkspaceActions,
} from '../../shared/workspace-context';

export function handlePPPRowClick(
  ev: MouseEvent<HTMLTableRowElement>,
  entry: PPPEntry,
  triggerOpen: (e: PPPEntry) => void,
  ws?: WorkspaceActions,
) {
  if ((ev.target as HTMLElement).closest('button, a, input, select')) return;
  if ((ev.ctrlKey || ev.metaKey) && ws && entry.session?.login) {
    ws.openInNewTab(
      sessionRoute(entry.session.login, entry.device_id, entry.observation_id),
      entry.session.login,
      ev.shiftKey,
    );
    return;
  }
  triggerOpen(entry);
}

export function handlePPPRowContextMenu(
  ev: MouseEvent<HTMLTableRowElement>,
  entry: PPPEntry,
  ws?: WorkspaceActions,
) {
  const session = entry.session;
  if (!session?.login || !ws) return;
  ev.preventDefault();
  ws.openSessionContextMenu(
    {
      login: session.login,
      ip: session.address || '',
      concentratorId: entry.device_id,
      concentratorName: entry.concentrator,
      observationId: entry.observation_id,
      rowId: session.row_id,
      cpeId: session.linked_device_name || undefined,
      online: session.state !== 'OFFLINE',
    },
    ev.clientX,
    ev.clientY,
  );
}
