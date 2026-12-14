import type { SessionDetailTab } from '../../shared/session-detail-tabs';
import { createContext } from 'react';
import type { PPResult } from '../../platform/wails/presentation';

export type EnlaceEntry = 'session' | 'client' | 'access-point';

export type SessionRouteTarget = {
  device: string;
  observation: string;
  row: string;
  login: string;
  originDevice?: string;
  originPPP?: boolean;
  enlaceEntry?: EnlaceEntry;
  inSheet?: boolean;
  tab?: SessionDetailTab;
};
export type SessionNavigation = {
  active: boolean;
  target?: SessionRouteTarget;
  returnOrigin?: string;
  consumeReturnOrigin?: () => void;
  open: (target: SessionRouteTarget) => void;
  back: () => void;
  leave: () => void;
};
export const SessionRoute = createContext<SessionNavigation | undefined>(
  undefined,
);

export type LinkedSessionTarget = {
  initialCurrent?: Promise<PPResult | undefined>;
  deviceID: string;
  observation: string;
  row: string;
  login?: string;
  originDevice?: string;
  enlaceEntry?: EnlaceEntry;
};
