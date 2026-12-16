import { useContext } from 'react';
import { ConsoleWorkspaceContext } from '../features/terminal/console-context';
import { ContextMenu, type ContextMenuEntry } from '../shared/ui/ContextMenu';
import { DEVICE_TABS } from '../features/equipment/equipment-role-options';
import {
  deviceRoute,
  sessionRoute,
  type DeviceContextTarget,
  type NavContextTarget,
  type SessionContextTarget,
} from '../shared/workspace-context';
import { workspaceAPI } from '../platform/wails/presentation';
import {
  DeviceMaintenanceDialog,
  DeviceNoteDialog,
  DeviceTrashDialog,
  WindowLimitDialog,
} from '../features/inventory/workspace-dialogs';

export type WorkspaceMenuState =
  | { kind: 'device'; target: DeviceContextTarget; x: number; y: number }
  | {
      kind: 'session';
      target: SessionContextTarget;
      x: number;
      y: number;
      onPing?: () => void;
    }
  | { kind: 'nav'; target: NavContextTarget; x: number; y: number };

export type WorkspaceDialogState =
  | { kind: 'window-limit' }
  | { kind: 'note'; device: DeviceContextTarget }
  | { kind: 'maintenance'; device: DeviceContextTarget }
  | { kind: 'trash'; device: DeviceContextTarget };

type MenuHandlers = {
  openRoute: (r: string) => void;
  openInNewTab: (r: string, l?: string, foreground?: boolean) => void;
  openInNewWindow: (r: string) => void;
  openAI: (scope?: string) => void;
  onEditDevice: (id: string) => void;
  toggleActive: (d: DeviceContextTarget) => void;
  endMaintenance: (d: DeviceContextTarget) => void;
  setDialog: (dlg: WorkspaceDialogState) => void;
  setNotice: (msg: string) => void;
};

function buildTabSubmenu(
  tabs: string[],
  makeRoute: (tab: string) => string,
  baseLabel: string,
  h: MenuHandlers,
): ContextMenuEntry[] {
  return tabs.map((tab) => ({
    kind: 'item',
    id: `tab-${tab}`,
    label: tab,
    onSelect: (sel) => {
      const route = makeRoute(tab);
      if (sel?.ctrlKey)
        h.openInNewTab(route, `${baseLabel} · ${tab}`, sel.shiftKey);
      else h.openRoute(route);
    },
  }));
}

function buildDeviceEditItems(
  d: DeviceContextTarget,
  h: MenuHandlers,
): ContextMenuEntry[] {
  return [
    { kind: 'separator' },
    {
      kind: 'item',
      id: 'edit',
      label: 'Editar',
      onSelect: () => h.onEditDevice(d.id),
    },
    {
      kind: 'item',
      id: 'active',
      label: d.active ? 'Inativar' : 'Ativar',
      onSelect: () => h.toggleActive(d),
    },
    {
      kind: 'item',
      id: 'maintenance',
      label: d.inMaintenance ? 'Encerrar manutenção' : 'Manutenção…',
      onSelect: () =>
        d.inMaintenance
          ? h.endMaintenance(d)
          : h.setDialog({ kind: 'maintenance', device: d }),
    },
    {
      kind: 'item',
      id: 'note',
      label: 'Observação',
      onSelect: () => h.setDialog({ kind: 'note', device: d }),
    },
    { kind: 'separator' },
    {
      kind: 'item',
      id: 'copy-ip',
      label: 'Copiar IP',
      disabled: !d.address,
      onSelect: () => {
        void workspaceAPI.copyText(d.address);
        h.setNotice(`IP ${d.address} copiado.`);
      },
    },
    {
      kind: 'item',
      id: 'copy-name',
      label: 'Copiar nome',
      disabled: !d.name,
      onSelect: () => {
        void workspaceAPI.copyText(d.name);
        h.setNotice(`Nome ${d.name} copiado.`);
      },
    },
    { kind: 'separator' },
    {
      kind: 'item',
      id: 'trash',
      label: 'Excluir',
      onSelect: () => h.setDialog({ kind: 'trash', device: d }),
    },
  ];
}

function buildDeviceMenu(
  d: DeviceContextTarget,
  h: MenuHandlers,
  console: React.ContextType<typeof ConsoleWorkspaceContext>,
): ContextMenuEntry[] {
  const dest = deviceRoute(d.id);
  const deviceTabs = DEVICE_TABS[d.role || 'other'] ?? DEVICE_TABS.other;
  return [
    {
      kind: 'item',
      id: 'open',
      label: 'Abrir',
      shortcut: 'Enter',
      onSelect: () => h.openRoute(dest),
    },
    {
      kind: 'item',
      id: 'open-tab',
      label: 'Abrir em nova aba',
      shortcut: 'Ctrl+clique',
      onSelect: (sel) => h.openInNewTab(dest, d.name, sel?.shiftKey),
    },
    {
      kind: 'item',
      id: 'open-window',
      label: 'Abrir em nova janela',
      onSelect: () => h.openInNewWindow(dest),
    },
    {
      kind: 'item',
      id: 'open-in-tab',
      label: 'Abrir na aba',
      submenu: buildTabSubmenu(
        deviceTabs,
        (tab) => deviceRoute(d.id, tab),
        d.name,
        h,
      ),
      submenuNote: 'Ctrl+clique: em nova aba',
      onSelect: () => {},
    },
    { kind: 'separator' },
    {
      kind: 'item',
      id: 'ask-ai',
      label: `Perguntar à IA sobre ${d.name}`,
      onSelect: () => h.openAI(d.name),
    },
    ...deviceConsoleItems(d, console),
    {
      kind: 'item',
      id: 'browser',
      label: 'Abrir no navegador',
      disabled: !d.address,
      onSelect: () => {
        void workspaceAPI.openExternalURL(`http://${d.address}`);
        h.setNotice(`Abrindo http://${d.address} no navegador…`);
      },
    },
    ...buildDeviceEditItems(d, h),
  ];
}

function deviceConsoleItems(
  d: DeviceContextTarget,
  console: React.ContextType<typeof ConsoleWorkspaceContext>,
): ContextMenuEntry[] {
  return [
    {
      kind: 'item',
      id: 'local-ping',
      label: 'Ping',
      disabled: !console || !d.active || !d.address,
      onSelect: () =>
        console?.ping({
          target: { device: d.id },
          address: d.address,
        }),
    },
    {
      kind: 'item',
      id: 'terminal',
      label: 'Terminal',
      disabled: !console || !d.active,
      onSelect: () => console?.terminal(d),
    },
  ];
}

const SESSION_MENU_TABS = ['Resumo', 'Tráfego', 'Enlace', 'Histórico'];

function buildSessionMenu(
  s: SessionContextTarget,
  onPing: (() => void) | undefined,
  h: MenuHandlers,
): ContextMenuEntry[] {
  const dest = sessionRoute(s.login, s.concentratorId, s.observationId);
  return [
    {
      kind: 'item',
      id: 'open',
      label: 'Abrir detalhe',
      shortcut: 'Enter',
      onSelect: () => h.openRoute(dest),
    },
    {
      kind: 'item',
      id: 'open-tab',
      label: 'Abrir em nova aba',
      shortcut: 'Ctrl+clique',
      onSelect: (sel) => h.openInNewTab(dest, s.login, sel?.shiftKey),
    },
    {
      kind: 'item',
      id: 'open-window',
      label: 'Abrir em nova janela',
      onSelect: () => h.openInNewWindow(dest),
    },
    {
      kind: 'item',
      id: 'open-in-tab',
      label: 'Abrir na aba',
      submenu: buildTabSubmenu(
        SESSION_MENU_TABS,
        (tab) => sessionRoute(s.login, s.concentratorId, s.observationId, tab),
        s.login,
        h,
      ),
      submenuNote: 'Ctrl+clique: em nova aba',
      onSelect: () => {},
    },
    { kind: 'separator' },
    {
      kind: 'item',
      id: 'ask-ai',
      label: 'Analisar com a IA',
      onSelect: () => h.openAI(s.login),
    },
    {
      kind: 'item',
      id: 'ping',
      label: 'Ping pelo concentrador',
      disabled: s.online === false,
      onSelect: () => (onPing ? onPing() : h.openRoute(dest)),
    },
    { kind: 'separator' },
    {
      kind: 'item',
      id: 'open-cpe',
      label: 'Abrir a CPE',
      disabled: !s.cpeId,
      title: s.cpeId ? undefined : 'Sem CPE vinculada',
      onSelect: () => {
        if (s.cpeId) h.openRoute(deviceRoute(s.cpeId));
      },
    },
    {
      kind: 'item',
      id: 'concentrator',
      label: 'Abrir o concentrador',
      disabled: !s.concentratorId,
      onSelect: () => {
        if (s.concentratorId) h.openRoute(deviceRoute(s.concentratorId));
      },
    },
    { kind: 'separator' },
    {
      kind: 'item',
      id: 'copy-ip',
      label: 'Copiar IP',
      disabled: !s.ip,
      onSelect: () => {
        void workspaceAPI.copyText(s.ip);
        h.setNotice(`IP ${s.ip} copiado.`);
      },
    },
    {
      kind: 'item',
      id: 'copy-login',
      label: 'Copiar login',
      onSelect: () => {
        void workspaceAPI.copyText(s.login);
        h.setNotice(`Login ${s.login} copiado.`);
      },
    },
  ];
}

function buildNavMenu(
  nav: NavContextTarget,
  h: MenuHandlers,
): ContextMenuEntry[] {
  if (nav.logScope)
    return [
      {
        kind: 'item',
        id: 'ask-ai',
        label: 'Analisar com a IA',
        onSelect: () => h.openAI(nav.logScope),
      },
    ];
  const items: ContextMenuEntry[] = [
    {
      kind: 'item',
      id: 'open',
      label: 'Abrir',
      shortcut: 'Enter',
      onSelect: () => h.openRoute(nav.route),
    },
    {
      kind: 'item',
      id: 'open-tab',
      label: 'Abrir em nova aba',
      shortcut: 'Ctrl+clique',
      onSelect: (sel) => h.openInNewTab(nav.route, nav.label, sel?.shiftKey),
    },
    {
      kind: 'item',
      id: 'open-window',
      label: 'Abrir em nova janela',
      onSelect: () => h.openInNewWindow(nav.route),
    },
  ];
  if (nav.aiScope) {
    items.push(
      { kind: 'separator' },
      {
        kind: 'item',
        id: 'ask-ai',
        label: `Perguntar à IA sobre ${nav.aiScope}`,
        onSelect: () => h.openAI(nav.aiScope),
      },
    );
  }
  return items;
}

function resolveMenuConfig(
  menu: WorkspaceMenuState | null,
  handlers: MenuHandlers,
  console: React.ContextType<typeof ConsoleWorkspaceContext>,
): { items: ContextMenuEntry[]; label: string; header?: string } | null {
  if (!menu) return null;
  if (menu.kind === 'device') {
    return {
      items: buildDeviceMenu(menu.target, handlers, console),
      label: `Ações de ${menu.target.name}`,
    };
  }
  if (menu.kind === 'session') {
    return {
      items: buildSessionMenu(menu.target, menu.onPing, handlers),
      label: `Ações de ${menu.target.login}`,
    };
  }
  return {
    items: buildNavMenu(menu.target, handlers),
    label: `Ações de ${menu.target.title}`,
    header: menu.target.title,
  };
}

function WorkspaceDialogs(p: {
  dialog: WorkspaceDialogState | null;
  busy: boolean;
  closeDialog: () => void;
  saveNote: (d: DeviceContextTarget, note: string) => Promise<string | null>;
  startMaint: (
    d: DeviceContextTarget,
    until: string,
    reason: string,
  ) => Promise<string | null>;
  confirmTrash: (d: DeviceContextTarget) => Promise<string | null>;
}) {
  if (!p.dialog) return null;
  if (p.dialog.kind === 'window-limit') {
    return <WindowLimitDialog onClose={p.closeDialog} />;
  }
  if (p.dialog.kind === 'note') {
    const dev = p.dialog.device;
    return (
      <DeviceNoteDialog
        device={dev}
        busy={p.busy}
        onClose={p.closeDialog}
        onSave={(n) => p.saveNote(dev, n)}
      />
    );
  }
  if (p.dialog.kind === 'maintenance') {
    const dev = p.dialog.device;
    return (
      <DeviceMaintenanceDialog
        device={dev}
        busy={p.busy}
        onClose={p.closeDialog}
        onStart={(u, r) => p.startMaint(dev, u, r)}
      />
    );
  }
  const dev = p.dialog.device;
  return (
    <DeviceTrashDialog
      device={dev}
      busy={p.busy}
      onClose={p.closeDialog}
      onConfirm={() => p.confirmTrash(dev)}
    />
  );
}

export function WorkspaceOverlays(p: {
  menu: WorkspaceMenuState | null;
  dialog: WorkspaceDialogState | null;
  busy: boolean;
  handlers: MenuHandlers;
  closeMenu: () => void;
  closeDialog: () => void;
  saveNote: (d: DeviceContextTarget, note: string) => Promise<string | null>;
  startMaint: (
    d: DeviceContextTarget,
    until: string,
    reason: string,
  ) => Promise<string | null>;
  confirmTrash: (d: DeviceContextTarget) => Promise<string | null>;
}) {
  const console = useContext(ConsoleWorkspaceContext);
  const activeMenu = resolveMenuConfig(p.menu, p.handlers, console);
  return (
    <>
      {p.menu && activeMenu && (
        <ContextMenu
          label={activeMenu.label}
          header={activeMenu.header}
          x={p.menu.x}
          y={p.menu.y}
          items={activeMenu.items}
          onClose={p.closeMenu}
        />
      )}
      <WorkspaceDialogs
        dialog={p.dialog}
        busy={p.busy}
        closeDialog={p.closeDialog}
        saveNote={p.saveNote}
        startMaint={p.startMaint}
        confirmTrash={p.confirmTrash}
      />
    </>
  );
}
