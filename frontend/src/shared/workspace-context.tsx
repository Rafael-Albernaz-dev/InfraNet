import { createContext, useContext } from 'react';

export type WorkspaceTabItem = {
  id: string;
  route: string;
  label: string;
};

export type DeviceContextTarget = {
  id: string;
  name: string;
  address: string;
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

export type WorkspaceActions = {
  isSecondaryWindow: boolean;
  openInNewTab: (route: string, label?: string) => void;
  openInNewWindow: (route: string) => void;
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
  registerDeviceLabel?: (id: string, name: string) => void;
  openAI?: (scope?: string) => void;
  trashedCount: number;
  setTrashedCount: (count: number) => void;
};

export const WorkspaceContext = createContext<WorkspaceActions | undefined>(
  undefined,
);

export function useWorkspace(): WorkspaceActions | undefined {
  return useContext(WorkspaceContext);
}

export function deviceRoute(id: string): string {
  return `ficha/${encodeURIComponent(id)}`;
}

export function sessionRoute(
  login: string,
  concentratorId?: string,
  observationId?: string,
): string {
  const params = new URLSearchParams();
  if (concentratorId) params.set('device', concentratorId);
  if (observationId) params.set('obs', observationId);
  const qs = params.toString();
  return `sessao/${encodeURIComponent(login)}${qs ? '?' + qs : ''}`;
}
