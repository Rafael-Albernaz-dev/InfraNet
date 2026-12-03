import type { KeyboardEvent as ReactKeyboardEvent } from 'react';

export function isContextMenuKey(
  e: ReactKeyboardEvent | KeyboardEvent,
): boolean {
  return e.key === 'ContextMenu' || (e.shiftKey && e.key === 'F10');
}

export function contextMenuPoint(el: HTMLElement): { x: number; y: number } {
  const rect = el.getBoundingClientRect();
  return {
    x: Math.round(rect.left + Math.min(24, rect.width / 2)),
    y: Math.round(rect.bottom + 2),
  };
}
