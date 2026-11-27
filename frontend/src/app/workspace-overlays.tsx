import { useContext } from 'react';
import { ConsoleWorkspaceContext } from '../features/terminal/console-context';
import { ContextMenu, type ContextMenuEntry } from '../shared/ui/ContextMenu';
import {
  deviceRoute,
  sessionRoute,
  type DeviceContextTarget,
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
    };

export type WorkspaceDialogState =
  | { kind: 'window-limit' }
  | { kind: 'note'; device: DeviceContextTarget }
  | { kind: 'maintenance'; device: DeviceContextTarget }
  | { kind: 'trash'; device: DeviceContextTarget };

type MenuHandlers = {
  openRoute: (r: string) => void;
  openInNewTab: (r: string, l?: string) => void;
  openInNewWindow: (r: string) => void;
  onEditDevice: (id: string) => void;
  toggleActive: (d: DeviceContextTarget) => void;
  endMaintenance: (d: DeviceContextTarget) => void;
  setDialog: (dlg: WorkspaceDialogState) => void;
  setNotice: (msg: string) => void;
};

function buildDeviceMenu(
  d: DeviceContextTarget,
  h: MenuHandlers,
  console: React.ContextType<typeof ConsoleWorkspaceContext>,
): ContextMenuEntry[] {
  const dest = deviceRoute(d.id);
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
      onSelect: () => h.openInNewTab(dest, d.name),
    },
    {
      kind: 'item',
      id: 'open-window',
      label: 'Abrir em nova janela',
      onSelect: () => h.openInNewWindow(dest),
    },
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
    { kind: 'separator' },
    {
      kind: 'item',
      id: 'trash',
      label: 'Excluir',
      onSelect: () => h.setDialog({ kind: 'trash', device: d }),
    },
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
          via: 'Deste computador',
        }),
    },
    { kind: 'separator' },
    {
      kind: 'item',
      id: 'terminal',
      label: 'Terminal',
      disabled: !console || !d.active,
      onSelect: () => console?.terminal(d),
    },
  ];
}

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
      label: 'Abrir',
      shortcut: 'Enter',
      onSelect: () => h.openRoute(dest),
    },
    {
      kind: 'item',
      id: 'open-tab',
      label: 'Abrir em nova aba',
      shortcut: 'Ctrl+clique',
      onSelect: () => h.openInNewTab(dest, s.login),
    },
    {
      kind: 'item',
      id: 'open-window',
      label: 'Abrir em nova janela',
      onSelect: () => h.openInNewWindow(dest),
    },
    { kind: 'separator' },
    {
      kind: 'item',
      id: 'ping',
      label: 'Ping pelo concentrador',
      disabled: s.online === false,
      onSelect: () => (onPing ? onPing() : h.openRoute(dest)),
    },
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
  let items: ContextMenuEntry[] | null = null;
  let label = '';
  if (p.menu?.kind === 'device') {
    items = buildDeviceMenu(p.menu.target, p.handlers, console);
    label = `Ações de ${p.menu.target.name}`;
  } else if (p.menu?.kind === 'session') {
    items = buildSessionMenu(p.menu.target, p.menu.onPing, p.handlers);
    label = `Ações de ${p.menu.target.login}`;
  }
  return (
    <>
      {p.menu && items && (
        <ContextMenu
          label={label}
          x={p.menu.x}
          y={p.menu.y}
          items={items}
          onClose={p.closeMenu}
        />
      )}
      {p.dialog?.kind === 'window-limit' && (
        <WindowLimitDialog onClose={p.closeDialog} />
      )}
      {p.dialog?.kind === 'note' && (
        <DeviceNoteDialog
          device={p.dialog.device}
          busy={p.busy}
          onClose={p.closeDialog}
          onSave={(n) =>
            p.saveNote(
              p.dialog!.kind === 'note'
                ? p.dialog!.device
                : (p.dialog as never),
              n,
            )
          }
        />
      )}
      {p.dialog?.kind === 'maintenance' && (
        <DeviceMaintenanceDialog
          device={p.dialog.device}
          busy={p.busy}
          onClose={p.closeDialog}
          onStart={(u, r) =>
            p.startMaint(
              p.dialog!.kind === 'maintenance'
                ? p.dialog!.device
                : (p.dialog as never),
              u,
              r,
            )
          }
        />
      )}
      {p.dialog?.kind === 'trash' && (
        <DeviceTrashDialog
          device={p.dialog.device}
          busy={p.busy}
          onClose={p.closeDialog}
          onConfirm={() =>
            p.confirmTrash(
              p.dialog!.kind === 'trash'
                ? p.dialog!.device
                : (p.dialog as never),
            )
          }
        />
      )}
    </>
  );
}
