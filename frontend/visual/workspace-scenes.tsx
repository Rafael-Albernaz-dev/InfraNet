import { Desktop } from '../src/app/desktop';
import { NavigationControlsContext } from '../src/app/navigation-controls';
import { Equipment } from '../src/app/pages/equipment';
import { WorkspaceTabBar } from '../src/app/workspace-tabs';
import { DeviceMaintenanceDialog } from '../src/features/inventory/workspace-dialogs';
import {
  ContextMenu,
  type ContextMenuEntry,
} from '../src/shared/ui/ContextMenu';
import {
  WorkspaceContext,
  type WorkspaceTabItem,
} from '../src/shared/workspace-context';

const noop = () => {};

const DEMO_DEVICE_MENU: ContextMenuEntry[] = [
  {
    kind: 'item',
    id: 'open',
    label: 'Abrir',
    shortcut: 'Enter',
    onSelect: noop,
  },
  {
    kind: 'item',
    id: 'tab',
    label: 'Abrir em nova aba',
    shortcut: 'Ctrl+clique',
    onSelect: noop,
  },
  { kind: 'item', id: 'win', label: 'Abrir em nova janela', onSelect: noop },
  { kind: 'separator' },
  { kind: 'item', id: 'edit', label: 'Editar', onSelect: noop },
  { kind: 'item', id: 'active', label: 'Inativar', onSelect: noop },
  { kind: 'item', id: 'maint', label: 'Manutenção…', onSelect: noop },
  { kind: 'item', id: 'note', label: 'Observação', onSelect: noop },
  { kind: 'separator' },
  { kind: 'item', id: 'web', label: 'Abrir no navegador', onSelect: noop },
  { kind: 'item', id: 'ip', label: 'Copiar IP', onSelect: noop },
  { kind: 'separator' },
  { kind: 'item', id: 'trash', label: 'Excluir', onSelect: noop },
];

const DEMO_TAB_MENU: ContextMenuEntry[] = [
  { kind: 'item', id: 'win', label: 'Mover para nova janela', onSelect: noop },
  { kind: 'separator' },
  {
    kind: 'item',
    id: 'close',
    label: 'Fechar aba',
    shortcut: 'botão do meio',
    onSelect: noop,
  },
  { kind: 'item', id: 'others', label: 'Fechar outras abas', onSelect: noop },
  {
    kind: 'item',
    id: 'reopen',
    label: 'Reabrir aba fechada',
    shortcut: 'Ctrl+Shift+T',
    disabled: true,
    onSelect: noop,
  },
];

function workspaceSceneTabs(scene: string): WorkspaceTabItem[] {
  if (scene === 'ws-barra-abas') {
    return [
      { id: 't1', route: 'equipamentos', label: 'Equipamentos' },
      { id: 't2', route: 'ficha/CCR-CENTRO', label: 'CCR-CENTRO' },
      { id: 't3', route: 'ficha/AP-NORTE', label: 'AP-NORTE' },
    ];
  }
  if (scene === 'ws-lixeira') {
    return [
      { id: 't1', route: 'equipamentos', label: 'Equipamentos' },
      { id: 't2', route: 'lixeira', label: 'Lixeira' },
    ];
  }
  return [{ id: 't1', route: 'equipamentos', label: 'Equipamentos' }];
}

function WorkspaceSceneOverlay({ scene }: { scene: string }) {
  if (scene === 'ws-lista-menu') {
    return (
      <ContextMenu
        label="Ações de CCR-CENTRO"
        x={840}
        y={260}
        items={DEMO_DEVICE_MENU}
        onClose={noop}
      />
    );
  }
  if (scene === 'ws-barra-abas') {
    return (
      <ContextMenu
        label="Ações da aba AP-NORTE"
        x={420}
        y={88}
        items={DEMO_TAB_MENU}
        onClose={noop}
      />
    );
  }
  if (scene === 'ws-dlg-manutencao') {
    return (
      <DeviceMaintenanceDialog
        device={{
          id: 'CCR-NORTE',
          name: 'CCR-NORTE',
          address: '192.0.2.2',
          revision: 1,
          active: true,
          inMaintenance: false,
        }}
        busy={false}
        onStart={async () => null}
        onClose={noop}
      />
    );
  }
  return null;
}

export function WorkspaceScene({
  scene,
  theme,
}: {
  scene: string;
  theme: string;
}) {
  const isTrash = scene === 'ws-lixeira';
  const tabs = workspaceSceneTabs(scene);
  return (
    <WorkspaceContext.Provider
      value={{
        isSecondaryWindow: false,
        openInNewTab: noop,
        openInNewWindow: noop,
        openDeviceContextMenu: noop,
        openSessionContextMenu: noop,
        trashedCount: isTrash ? 2 : 1,
        setTrashedCount: noop,
      }}
    >
      <NavigationControlsContext.Provider
        value={{
          back: noop,
          forward: noop,
          canBack: false,
          canForward: false,
          sheetTab: 'Resumo',
          sheetSubTab: '',
          setSheetTab: noop,
          setSheetSubTab: noop,
          eventsSub: 'general',
          setEventsSub: noop,
          pppScreen: 'sessions',
          setPPPScreen: noop,
          sessionTab: 'information',
          setSessionTab: noop,
        }}
      >
        <Desktop
          page={isTrash ? 'lixeira' : 'equipment'}
          navigate={noop}
          brand={{ name: 'Empresa-0001', accent: 'teal', logo: '' }}
          account="Administrador"
          theme={theme}
          setTheme={noop}
          connected
          busy={false}
          companies={[{ id: 'visual', name: 'Empresa-0001', count: 5 }]}
          activeProfile="visual"
          create={noop}
          enter={noop}
          logout={noop}
          unavailable={noop}
          tabBar={
            <WorkspaceTabBar
              tabs={tabs}
              activeIndex={tabs.length - 1}
              closedCount={0}
              onSelect={noop}
              onClose={noop}
              onCloseOthers={noop}
              onReopenClosed={noop}
              onMoveToWindow={noop}
            />
          }
          inventory={
            <Equipment
              profile="visual"
              activation="fixture"
              connected
              trashPage={isTrash}
              targetID={scene === 'ws-barra-abas' ? 'AP-NORTE' : undefined}
            />
          }
        >
          <WorkspaceSceneOverlay scene={scene} />
        </Desktop>
      </NavigationControlsContext.Provider>
    </WorkspaceContext.Provider>
  );
}
