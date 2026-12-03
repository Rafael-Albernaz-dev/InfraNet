import { useContext, useRef } from 'react';
import { TabNavContext, useWorkspace } from '../workspace-context';
import { contextMenuPoint, isContextMenuKey } from './context-menu-utils';
import { Button } from './Button';

function nextTabIndex(key: string, index: number, length: number): number {
  if (key === 'ArrowRight') return (index + 1) % length;
  if (key === 'ArrowLeft') return (index + length - 1) % length;
  if (key === 'Home') return 0;
  if (key === 'End') return length - 1;
  return -1;
}

export function Tabs<T extends string>({
  items,
  value,
  onChange,
  label,
  sub = false,
}: {
  items: readonly (readonly [T, string])[];
  value: T;
  onChange: (value: T) => void;
  label: string;
  sub?: boolean;
}) {
  const ref = useRef<HTMLDivElement>(null);
  const ws = useWorkspace();
  const resolveNav = useContext(TabNavContext);
  return (
    <div
      ref={ref}
      role="tablist"
      aria-label={label}
      className={`tabs ${sub ? 'subtabs' : ''}`}
    >
      {items.map(([id, title], i) => {
        const navTarget = resolveNav?.(id, title);
        return (
          <Button
            key={id}
            role="tab"
            aria-selected={value === id}
            tabIndex={value === id ? 0 : -1}
            className={value === id ? 'on' : ''}
            onMouseDown={(e) => {
              if (e.button === 1 && navTarget && ws) e.preventDefault();
            }}
            onAuxClick={(e) => {
              if (e.button !== 1 || !navTarget || !ws) return;
              e.preventDefault();
              ws.openInNewTab(navTarget.route, navTarget.label, false);
            }}
            onClick={(e) => {
              if ((e.ctrlKey || e.metaKey) && navTarget && ws) {
                e.preventDefault();
                ws.openInNewTab(navTarget.route, navTarget.label, e.shiftKey);
                return;
              }
              onChange(id);
            }}
            onContextMenu={(e) => {
              if (!navTarget || !ws?.openNavContextMenu) return;
              e.preventDefault();
              ws.openNavContextMenu(navTarget, e.clientX, e.clientY);
            }}
            onKeyDown={(event) => {
              if (
                isContextMenuKey(event) &&
                navTarget &&
                ws?.openNavContextMenu
              ) {
                event.preventDefault();
                const pt = contextMenuPoint(event.currentTarget);
                ws.openNavContextMenu(navTarget, pt.x, pt.y);
                return;
              }
              const next = nextTabIndex(event.key, i, items.length);
              if (next < 0) return;
              event.preventDefault();
              onChange(items[next][0]);
              ref.current
                ?.querySelectorAll<HTMLButtonElement>('[role=tab]')
                .item(next)
                ?.focus();
            }}
          >
            {title}
          </Button>
        );
      })}
    </div>
  );
}
