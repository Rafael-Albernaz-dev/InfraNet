import type { ReactNode } from 'react';
import {
  deviceRoute,
  sessionRoute,
  useWorkspace,
  type DeviceContextTarget,
  type SessionContextTarget,
} from '../workspace-context';
import { Button } from './Button';
import { contextMenuPoint, isContextMenuKey } from './context-menu-utils';

export function DeviceLink({
  id,
  name,
  device,
  className = 'link-control',
  as = 'button',
  tab,
  subTab,
  title,
  onOpen,
  children,
}: {
  id: string;
  name: string;
  device?: Partial<DeviceContextTarget>;
  className?: string;
  as?: 'button' | 'link';
  tab?: string;
  subTab?: string;
  title?: string;
  onOpen?: (id: string) => void;
  children?: ReactNode;
}) {
  const ws = useWorkspace();
  const route = deviceRoute(id, tab, subTab);
  const resolveTarget = (): DeviceContextTarget =>
    ws?.resolveDeviceTarget?.(id) || {
      id,
      name,
      address: device?.address || '',
      role: device?.role,
      revision: device?.revision ?? 0,
      active: device?.active ?? true,
      note: device?.note,
      inMaintenance: device?.inMaintenance ?? false,
    };
  const handlers = {
    className,
    title,
    onMouseDown: (e: React.MouseEvent) => {
      if (e.button === 1 && ws) e.preventDefault();
    },
    onAuxClick: (e: React.MouseEvent) => {
      if (e.button !== 1 || !ws) return;
      e.preventDefault();
      e.stopPropagation();
      ws.openInNewTab(route, name, false);
    },
    onClick: (e: React.MouseEvent) => {
      if (as === 'link') e.preventDefault();
      e.stopPropagation();
      if ((e.ctrlKey || e.metaKey) && ws) {
        ws.openInNewTab(route, name, e.shiftKey);
        return;
      }
      if (onOpen) onOpen(id);
      else ws?.openRoute?.(route);
    },
    onContextMenu: (e: React.MouseEvent) => {
      if (!ws) return;
      e.preventDefault();
      e.stopPropagation();
      ws.openDeviceContextMenu(resolveTarget(), e.clientX, e.clientY);
    },
    onKeyDown: (e: React.KeyboardEvent) => {
      if (!isContextMenuKey(e) || !ws) return;
      e.preventDefault();
      e.stopPropagation();
      const pt = contextMenuPoint(e.currentTarget as HTMLElement);
      ws.openDeviceContextMenu(resolveTarget(), pt.x, pt.y);
    },
  };
  if (as === 'link') {
    return (
      <a href={`#${route}`} {...handlers}>
        {children ?? name}
      </a>
    );
  }
  return <Button {...handlers}>{children ?? name}</Button>;
}

export function SessionLink({
  session,
  className = 'link-control',
  ariaLabel,
  onOpen,
  onPing,
  children,
}: {
  session: SessionContextTarget;
  className?: string;
  ariaLabel?: string;
  onOpen?: (trigger?: HTMLElement) => void;
  onPing?: () => void;
  children?: ReactNode;
}) {
  const ws = useWorkspace();
  const route = sessionRoute(
    session.login,
    session.concentratorId,
    session.observationId,
  );
  return (
    <Button
      className={className}
      aria-label={ariaLabel}
      onMouseDown={(e) => {
        if (e.button === 1 && ws) e.preventDefault();
      }}
      onAuxClick={(e) => {
        if (e.button !== 1 || !ws) return;
        e.preventDefault();
        e.stopPropagation();
        ws.openInNewTab(route, session.login, false);
      }}
      onClick={(e) => {
        e.stopPropagation();
        if ((e.ctrlKey || e.metaKey) && ws) {
          ws.openInNewTab(route, session.login, e.shiftKey);
          return;
        }
        if (onOpen) onOpen(e.currentTarget);
        else ws?.openRoute?.(route);
      }}
      onContextMenu={(e) => {
        if (!ws) return;
        e.preventDefault();
        e.stopPropagation();
        ws.openSessionContextMenu(session, e.clientX, e.clientY, onPing);
      }}
      onKeyDown={(e) => {
        if (!isContextMenuKey(e) || !ws) return;
        e.preventDefault();
        e.stopPropagation();
        const pt = contextMenuPoint(e.currentTarget);
        ws.openSessionContextMenu(session, pt.x, pt.y, onPing);
      }}
    >
      {children ?? session.login}
    </Button>
  );
}
