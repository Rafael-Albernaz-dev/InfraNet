import {
  useEffect,
  useLayoutEffect,
  useRef,
  useState,
  type RefObject,
} from 'react';

export type ContextMenuSelection = {
  ctrlKey: boolean;
  shiftKey: boolean;
};

export type ContextMenuEntry =
  | { kind: 'separator' }
  | {
      kind: 'item';
      id: string;
      label: string;
      shortcut?: string;
      disabled?: boolean;
      title?: string;
      submenu?: ContextMenuEntry[];
      submenuNote?: string;
      onSelect: (sel?: ContextMenuSelection) => void;
    };

function clampMenuPosition(el: HTMLElement | null, x: number, y: number): void {
  if (!el) return;
  const win = el.ownerDocument.defaultView;
  const vw = win?.innerWidth || 1440;
  const vh = win?.innerHeight || 900;
  el.style.left = `${x}px`;
  el.style.top = `${y}px`;
  const r = el.getBoundingClientRect();
  const nextLeft = Math.max(8, Math.min(x, vw - r.width - 8));
  const nextTop = Math.max(8, Math.min(y, vh - r.height - 8));
  el.style.left = `${nextLeft}px`;
  el.style.top = `${nextTop}px`;
  el.style.maxHeight = `${Math.max(120, vh - nextTop - 8)}px`;
}

function positionSubmenu(
  sub: HTMLElement | null,
  parentMenu: HTMLElement | null,
  trigger: HTMLElement | null,
): void {
  if (!sub || !parentMenu || !trigger) return;
  const win = sub.ownerDocument.defaultView;
  const vw = win?.innerWidth || 1440;
  const vh = win?.innerHeight || 900;
  const rm = parentMenu.getBoundingClientRect();
  const ri = trigger.getBoundingClientRect();
  const rs = sub.getBoundingClientRect();
  const posX =
    rm.right + rs.width + 8 > vw
      ? Math.max(8, rm.left - rs.width)
      : rm.right - 2;
  const posY = Math.max(8, Math.min(ri.top - 6, vh - rs.height - 8));
  sub.style.left = `${posX}px`;
  sub.style.top = `${posY}px`;
  sub.style.maxHeight = `${Math.max(120, vh - posY - 8)}px`;
}

function moveMenuFocus(
  container: HTMLElement | null,
  delta: number,
): HTMLButtonElement | undefined {
  if (!container) return undefined;
  const buttons = Array.from(
    container.querySelectorAll<HTMLButtonElement>(
      'button[role="menuitem"]:not(:disabled)',
    ),
  );
  if (!buttons.length) return undefined;
  const cur = container.ownerDocument.activeElement as HTMLButtonElement | null;
  const idx = cur ? buttons.indexOf(cur) : -1;
  const nextIdx = idx < 0 ? 0 : (idx + delta + buttons.length) % buttons.length;
  buttons[nextIdx]?.focus();
  return buttons[nextIdx];
}

function MenuButtons({
  items,
  openSubId,
  onToggleSub,
  onSelect,
}: {
  items: ContextMenuEntry[];
  openSubId: string;
  onToggleSub: (id: string, trigger: HTMLButtonElement) => void;
  onSelect: (
    item: Extract<ContextMenuEntry, { kind: 'item' }>,
    ev: { ctrlKey: boolean; metaKey: boolean; shiftKey: boolean },
  ) => void;
}) {
  return (
    <>
      {items.map((item, idx) =>
        item.kind === 'separator' ? (
          <hr key={`sep-${idx}`} />
        ) : (
          <button
            key={item.id}
            type="button"
            className="mi"
            role="menuitem"
            aria-haspopup={item.submenu?.length ? 'menu' : undefined}
            aria-expanded={
              item.submenu?.length ? openSubId === item.id : undefined
            }
            disabled={item.disabled}
            title={item.title}
            onClick={(e) => {
              if (item.disabled) return;
              if (item.submenu?.length) {
                onToggleSub(item.id, e.currentTarget);
                return;
              }
              onSelect(item, e);
            }}
            onAuxClick={(e) => {
              if (e.button !== 1 || item.disabled || item.submenu?.length)
                return;
              e.preventDefault();
              onSelect(item, {
                ctrlKey: true,
                metaKey: false,
                shiftKey: false,
              });
            }}
            onKeyDown={(e) => {
              if (item.submenu?.length && e.key === 'ArrowRight') {
                e.preventDefault();
                onToggleSub(item.id, e.currentTarget);
              }
            }}
          >
            <span>{item.label}</span>
            {(item.shortcut || item.submenu?.length) && (
              <>
                <span className="grow" />
                <span className="muted">
                  {item.submenu?.length ? '›' : item.shortcut}
                </span>
              </>
            )}
          </button>
        ),
      )}
    </>
  );
}

function useContextMenuLifecycle(p: {
  ref: RefObject<HTMLDivElement | null>;
  subRef: RefObject<HTMLDivElement | null>;
  subTriggerRef: RefObject<HTMLButtonElement | null>;
  openSubId: string;
  setOpenSubId: (id: string) => void;
  onClose: () => void;
}) {
  const { ref, subRef, subTriggerRef, openSubId, setOpenSubId, onClose } = p;
  useEffect(() => {
    const doc = ref.current?.ownerDocument;
    if (!doc) return;
    ref.current
      ?.querySelector<HTMLButtonElement>(
        'button[role="menuitem"]:not(:disabled)',
      )
      ?.focus({ preventScroll: true });
    const onPointerDown = (e: PointerEvent) => {
      if (
        e.target instanceof Node &&
        !ref.current?.contains(e.target) &&
        !subRef.current?.contains(e.target)
      ) {
        onClose();
      }
    };
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Escape') {
        e.preventDefault();
        if (openSubId) {
          setOpenSubId('');
          subTriggerRef.current?.focus();
        } else {
          onClose();
        }
      } else if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
        e.preventDefault();
        const scope = subRef.current?.contains(doc.activeElement)
          ? subRef.current
          : ref.current;
        moveMenuFocus(scope, e.key === 'ArrowDown' ? 1 : -1);
      } else if (e.key === 'ArrowLeft' && openSubId) {
        e.preventDefault();
        setOpenSubId('');
        subTriggerRef.current?.focus();
      }
    };
    doc.addEventListener('pointerdown', onPointerDown);
    doc.addEventListener('keydown', onKeyDown);
    return () => {
      doc.removeEventListener('pointerdown', onPointerDown);
      doc.removeEventListener('keydown', onKeyDown);
    };
  }, [ref, subRef, subTriggerRef, openSubId, setOpenSubId, onClose]);
}

export function ContextMenu({
  label,
  header,
  wrapHeader,
  x,
  y,
  items,
  onClose,
}: {
  label: string;
  header?: string;
  wrapHeader?: boolean;
  x: number;
  y: number;
  items: ContextMenuEntry[];
  onClose: () => void;
}) {
  const ref = useRef<HTMLDivElement>(null);
  const subRef = useRef<HTMLDivElement>(null);
  const subTriggerRef = useRef<HTMLButtonElement | null>(null);
  const [openSubId, setOpenSubId] = useState('');

  useLayoutEffect(() => {
    clampMenuPosition(ref.current, x, y);
  }, [x, y, items.length, header]);

  const activeSub = items.find(
    (item): item is Extract<ContextMenuEntry, { kind: 'item' }> =>
      item.kind === 'item' &&
      item.id === openSubId &&
      Boolean(item.submenu?.length),
  );

  useLayoutEffect(() => {
    if (activeSub)
      positionSubmenu(subRef.current, ref.current, subTriggerRef.current);
  }, [activeSub]);

  useContextMenuLifecycle({
    ref,
    subRef,
    subTriggerRef,
    openSubId,
    setOpenSubId,
    onClose,
  });

  const runItem = (
    item: Extract<ContextMenuEntry, { kind: 'item' }>,
    ev: { ctrlKey: boolean; metaKey: boolean; shiftKey: boolean },
  ) => {
    onClose();
    item.onSelect({ ctrlKey: ev.ctrlKey || ev.metaKey, shiftKey: ev.shiftKey });
  };

  return (
    <>
      <div
        ref={ref}
        className={wrapHeader ? 'dd ctx ctx-wrap' : 'dd ctx'}
        role="menu"
        aria-label={label}
      >
        {header && <p className="muted ctx-rot">{header}</p>}
        <MenuButtons
          items={items}
          openSubId={openSubId}
          onToggleSub={(id, trigger) => {
            subTriggerRef.current = trigger;
            setOpenSubId((cur) => (cur === id ? '' : id));
          }}
          onSelect={runItem}
        />
      </div>
      {activeSub?.submenu && (
        <div
          ref={subRef}
          className="dd ctx ctx-sub"
          role="menu"
          aria-label={activeSub.label}
        >
          <MenuButtons
            items={activeSub.submenu}
            openSubId=""
            onToggleSub={() => {}}
            onSelect={runItem}
          />
          {activeSub.submenuNote && (
            <>
              <hr />
              <p className="muted ctx-rot">{activeSub.submenuNote}</p>
            </>
          )}
        </div>
      )}
    </>
  );
}
