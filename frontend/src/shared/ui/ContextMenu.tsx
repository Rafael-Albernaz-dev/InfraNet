import { useEffect, useRef } from 'react';

export type ContextMenuEntry =
  | { kind: 'separator' }
  | {
      kind: 'item';
      id: string;
      label: string;
      shortcut?: string;
      disabled?: boolean;
      title?: string;
      onSelect: () => void;
    };

export function ContextMenu({
  label,
  x,
  y,
  items,
  onClose,
}: {
  label: string;
  x: number;
  y: number;
  items: ContextMenuEntry[];
  onClose: () => void;
}) {
  const ref = useRef<HTMLDivElement>(null);
  useEffect(() => {
    const doc = ref.current?.ownerDocument;
    if (!doc) return;
    const first = ref.current?.querySelector<HTMLButtonElement>(
      'button[role="menuitem"]:not(:disabled)',
    );
    first?.focus({ preventScroll: true });
    const onPointerDown = (e: PointerEvent) => {
      if (e.target instanceof Node && !ref.current?.contains(e.target)) {
        onClose();
      }
    };
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Escape') {
        e.preventDefault();
        onClose();
      }
    };
    doc.addEventListener('pointerdown', onPointerDown);
    doc.addEventListener('keydown', onKeyDown);
    return () => {
      doc.removeEventListener('pointerdown', onPointerDown);
      doc.removeEventListener('keydown', onKeyDown);
    };
  }, [onClose]);

  const winW = typeof window !== 'undefined' ? window.innerWidth : 1280;
  const winH = typeof window !== 'undefined' ? window.innerHeight : 800;
  const left = Math.max(8, Math.min(x, winW - 260));
  const top = Math.max(
    8,
    Math.min(y, winH - Math.min(440, items.length * 36 + 24)),
  );

  return (
    <div
      ref={ref}
      className="dd ctx"
      role="menu"
      aria-label={label}
      style={{ left: `${left}px`, top: `${top}px` }}
    >
      {items.map((item, idx) =>
        item.kind === 'separator' ? (
          <hr key={`sep-${idx}`} />
        ) : (
          <button
            key={item.id}
            type="button"
            className="mi"
            role="menuitem"
            disabled={item.disabled}
            title={item.title}
            onClick={() => {
              if (item.disabled) return;
              onClose();
              item.onSelect();
            }}
          >
            <span>{item.label}</span>
            {item.shortcut && (
              <>
                <span className="grow" />
                <span className="muted">{item.shortcut}</span>
              </>
            )}
          </button>
        ),
      )}
    </div>
  );
}
