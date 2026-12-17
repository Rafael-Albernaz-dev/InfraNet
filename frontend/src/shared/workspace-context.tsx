import { createContext, useContext } from 'react';

export type WorkspaceTabItem = {
  id: string;
  route: string;
  label: string;
  unread?: boolean;
  originId?: string;
};

export type DeviceContextTarget = {
  id: string;
  name: string;
  address: string;
  role?: string;
  revision: number;
  active: boolean;
  note?: string;
  inMaintenance: boolean;
};

export type SessionContextTarget = {
  login: string;
  ip: string;
  concentratorId: string;
  concentratorName?: string;
  observationId?: string;
  rowId?: string;
  cpeId?: string;
  online?: boolean;
};

export type NavContextTarget = {
  title: string;
  route: string;
  label: string;
  aiScope?: string;
  logScope?: string;
};

export type WorkspaceActions = {
  isSecondaryWindow: boolean;
  openInNewTab: (route: string, label?: string, foreground?: boolean) => void;
  openInNewWindow: (route: string) => void;
  openRoute?: (route: string) => void;
  openDeviceContextMenu: (
    target: DeviceContextTarget,
    x: number,
    y: number,
  ) => void;
  openSessionContextMenu: (
    target: SessionContextTarget,
    x: number,
    y: number,
    onPing?: () => void,
  ) => void;
  openNavContextMenu?: (target: NavContextTarget, x: number, y: number) => void;
  registerDeviceLabel?: (id: string, name: string) => void;
  registerDeviceTargets?: (devices: DeviceContextTarget[]) => void;
  resolveDeviceTarget?: (id: string) => DeviceContextTarget | undefined;
  openAI?: (scope?: string) => void;
  trashedCount: number;
  setTrashedCount: (count: number) => void;
};

export const WorkspaceContext = createContext<WorkspaceActions | undefined>(
  undefined,
);

export type TabNavResolver = (
  tabId: string,
  tabTitle: string,
) => NavContextTarget | undefined;

export const TabNavContext = createContext<TabNavResolver | undefined>(
  undefined,
);

export function useWorkspace(): WorkspaceActions | undefined {
  return useContext(WorkspaceContext);
}

export function deviceRoute(id: string, tab?: string, sub?: string): string {
  const base = `ficha/${encodeURIComponent(id)}`;
  const params = new URLSearchParams();
  if (tab) params.set('aba', tab);
  if (sub) params.set('sub', sub);
  const qs = params.toString();
  return qs ? `${base}?${qs}` : base;
}

export function sessionRoute(
  login: string,
  concentratorId?: string,
  observationId?: string,
  tab?: string,
): string {
  const params = new URLSearchParams();
  if (concentratorId) params.set('device', concentratorId);
  if (observationId) params.set('obs', observationId);
  if (tab) params.set('aba', tab);
  const qs = params.toString();
  return `sessao/${encodeURIComponent(login)}${qs ? '?' + qs : ''}`;
}
