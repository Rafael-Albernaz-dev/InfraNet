import { useState } from 'react';
import { Button } from '../shared/ui/Button';
import { ContextMenu, type ContextMenuEntry } from '../shared/ui/ContextMenu';
import type { WorkspaceTabItem } from '../shared/workspace-context';

type TabBarProps = {
  tabs: WorkspaceTabItem[];
  activeIndex: number;
  closedCount: number;
  onSelect: (index: number) => void;
  onClose: (index: number) => void;
  onCloseOthers: (index: number) => void;
  onReopenClosed: () => void;
  onMoveToWindow: (index: number) => void;
};

function buildTabMenuItems(p: TabBarProps, index: number): ContextMenuEntry[] {
  const onlyOne = p.tabs.length < 2;
  return [
    {
      kind: 'item',
      id: 'move-window',
      label: 'Mover para nova janela',
      disabled: onlyOne,
      title: onlyOne ? 'É a única aba' : undefined,
      onSelect: () => p.onMoveToWindow(index),
    },
    { kind: 'separator' },
    {
      kind: 'item',
      id: 'close-tab',
      label: 'Fechar aba',
      shortcut: 'botão do meio',
      disabled: onlyOne,
      title: onlyOne ? 'É a única aba' : undefined,
      onSelect: () => p.onClose(index),
    },
    {
      kind: 'item',
      id: 'close-others',
      label: 'Fechar outras abas',
      disabled: onlyOne,
      title: onlyOne ? 'É a única aba' : undefined,
      onSelect: () => p.onCloseOthers(index),
    },
    {
      kind: 'item',
      id: 'reopen-tab',
      label: 'Reabrir aba fechada',
      shortcut: 'Ctrl+Shift+T',
      disabled: p.closedCount === 0,
      title: p.closedCount === 0 ? 'Nenhuma aba fechada' : undefined,
      onSelect: p.onReopenClosed,
    },
  ];
}

export function WorkspaceTabBar(p: TabBarProps) {
  const [menu, setMenu] = useState<{
    index: number;
    x: number;
    y: number;
  } | null>(null);
  const menuTab = menu ? p.tabs[menu.index] : undefined;

  return (
    <>
      <div className="ws-abas" role="tablist" aria-label="Abas abertas">
        {p.tabs.map((tab, i) => (
          <span
            key={tab.id}
            className={`ws-aba${i === p.activeIndex ? ' on' : ''}`}
            role="tab"
            aria-selected={i === p.activeIndex}
            tabIndex={0}
            title={tab.label}
            onClick={() => p.onSelect(i)}
            onAuxClick={(e) => {
              if (e.button === 1) {
                e.preventDefault();
                p.onClose(i);
              }
            }}
            onContextMenu={(e) => {
              e.preventDefault();
              setMenu({ index: i, x: e.clientX, y: e.clientY });
            }}
            onKeyDown={(e) => {
              if (e.key === 'Enter' || e.key === ' ') {
                e.preventDefault();
                p.onSelect(i);
              }
            }}
          >
            <span className="ws-t">{tab.label}</span>
            {p.tabs.length > 1 && (
              <Button
                className="ws-x"
                aria-label={`Fechar aba ${tab.label}`}
                onClick={(e) => {
                  e.stopPropagation();
                  p.onClose(i);
                }}
              >
                ×
              </Button>
            )}
          </span>
        ))}
        <span className="grow" />
        {p.closedCount > 0 && (
          <Button
            className="lin-btn"
            title="Ctrl+Shift+T"
            onClick={p.onReopenClosed}
          >
            Reabrir aba fechada
          </Button>
        )}
      </div>
      {menu && menuTab && (
        <ContextMenu
          label={`Ações da aba ${menuTab.label}`}
          x={menu.x}
          y={menu.y}
          items={buildTabMenuItems(p, menu.index)}
          onClose={() => setMenu(null)}
        />
      )}
    </>
  );
}
