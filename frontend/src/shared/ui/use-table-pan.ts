import { useCallback, useEffect, useRef } from 'react';
import type { KeyboardEvent, MouseEvent as ReactMouseEvent } from 'react';

const INTERACTIVE_SELECTOR = 'a,button,input,select,label,textarea,summary';

export function isInteractiveTarget(target: EventTarget | null): boolean {
  return (
    target instanceof Element && Boolean(target.closest(INTERACTIVE_SELECTOR))
  );
}

type PanState = {
  el: HTMLDivElement;
  startX: number;
  startScroll: number;
  moved: boolean;
};

export function useTableHorizontalDrag() {
  const panRef = useRef<PanState | null>(null);
  const suppressClickRef = useRef(false);
  const cleanupRef = useRef<(() => void) | null>(null);

  useEffect(() => () => cleanupRef.current?.(), []);

  const onMouseDown = useCallback((event: ReactMouseEvent<HTMLDivElement>) => {
    if (event.button !== 0) return;
    const container = event.currentTarget;
    if (
      isInteractiveTarget(event.target) ||
      (event.target instanceof Element &&
        event.target.closest('[draggable="true"],.drag')) ||
      container.scrollWidth <= container.clientWidth
    ) {
      return;
    }
    const doc = container.ownerDocument;
    panRef.current = {
      el: container,
      startX: event.clientX,
      startScroll: container.scrollLeft,
      moved: false,
    };
    const onMove = (moveEvent: MouseEvent) => {
      const pan = panRef.current;
      if (!pan) return;
      const dx = moveEvent.clientX - pan.startX;
      if (!pan.moved && Math.abs(dx) > 4) {
        pan.moved = true;
        pan.el.classList.add('arrastando12');
      }
      if (pan.moved) {
        pan.el.scrollLeft = pan.startScroll - dx;
        moveEvent.preventDefault();
      }
    };
    const onUp = () => {
      const pan = panRef.current;
      panRef.current = null;
      cleanupRef.current?.();
      cleanupRef.current = null;
      if (pan?.moved) {
        suppressClickRef.current = true;
        setTimeout(() => {
          suppressClickRef.current = false;
          pan.el.classList.remove('arrastando12');
        }, 0);
      }
    };
    doc.addEventListener('mousemove', onMove);
    doc.addEventListener('mouseup', onUp);
    cleanupRef.current = () => {
      doc.removeEventListener('mousemove', onMove);
      doc.removeEventListener('mouseup', onUp);
    };
  }, []);

  const consumeSuppressedClick = useCallback(() => {
    if (!suppressClickRef.current) return false;
    suppressClickRef.current = false;
    return true;
  }, []);

  return { onMouseDown, consumeSuppressedClick };
}

export function buildRowInteractions(p: {
  id: string;
  selected: boolean;
  className?: string;
  onOpen?: (event: ReactMouseEvent<HTMLTableRowElement>) => void;
  onDoubleClick?: (event: ReactMouseEvent<HTMLTableRowElement>) => void;
  onKeyDown?: (event: KeyboardEvent<HTMLTableRowElement>) => void;
  onContextMenu?: (event: ReactMouseEvent<HTMLTableRowElement>) => void;
  onSelect: (id: string) => void;
  consumeSuppressedClick: () => boolean;
}) {
  const {
    id,
    selected,
    className,
    onOpen,
    onDoubleClick,
    onKeyDown,
    onContextMenu,
    onSelect,
    consumeSuppressedClick,
  } = p;
  const classes = [className, selected ? 'sel12' : '']
    .filter(Boolean)
    .join(' ');
  return {
    className: classes || undefined,
    'data-selected': selected ? 'true' : undefined,
    onClick: (event: ReactMouseEvent<HTMLTableRowElement>) => {
      if (consumeSuppressedClick()) {
        event.preventDefault();
        event.stopPropagation();
        return;
      }
      if (isInteractiveTarget(event.target)) return;
      if ((event.ctrlKey || event.metaKey) && onOpen) {
        event.preventDefault();
        onOpen(event);
        return;
      }
      onSelect(id);
    },
    onDoubleClick: (event: ReactMouseEvent<HTMLTableRowElement>) => {
      if (isInteractiveTarget(event.target)) return;
      if (onDoubleClick) {
        onDoubleClick(event);
        return;
      }
      onOpen?.(event);
    },
    onKeyDown: (event: KeyboardEvent<HTMLTableRowElement>) => {
      if (
        (event.key === 'ContextMenu' ||
          (event.shiftKey && event.key === 'F10')) &&
        onContextMenu
      ) {
        event.preventDefault();
        const rect = event.currentTarget.getBoundingClientRect();
        onContextMenu({
          ...event,
          clientX: rect.left + 40,
          clientY: rect.bottom,
          preventDefault: () => event.preventDefault(),
        } as unknown as ReactMouseEvent<HTMLTableRowElement>);
        return;
      }
      if (onKeyDown) {
        onKeyDown(event);
        return;
      }
      if (
        event.key === 'Enter' &&
        !isInteractiveTarget(event.target) &&
        onOpen
      ) {
        event.preventDefault();
        onOpen(event as unknown as ReactMouseEvent<HTMLTableRowElement>);
      }
    },
    onContextMenu: (event: ReactMouseEvent<HTMLTableRowElement>) => {
      event.preventDefault();
      onContextMenu?.(event);
    },
  };
}
