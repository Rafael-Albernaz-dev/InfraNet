import type { SessionDetailTab } from '../shared/session-detail-tabs';
import { createContext } from 'react';
import type { PPPScreen } from '../platform/wails/ppp-catalog';

export type EventsSubPage = 'general' | 'drops' | 'logs';
export type { SessionDetailTab } from '../shared/session-detail-tabs';

export type TabBinding = {
  id: string;
  originId?: string;
  activate: (id: string) => void;
};
export type NavigationControls = {
  bindWorkspace?: (binding?: TabBinding) => void;
  back: () => void;
  forward: () => void;
  canBack: boolean;
  canForward: boolean;
  sheetTab: string;
  sheetSubTab: string;
  setSheetTab: (tab: string, subTab?: string) => void;
  setSheetSubTab: (subTab: string) => void;
  eventsSub: EventsSubPage;
  setEventsSub: (sub: EventsSubPage) => void;
  pppScreen: Exclude<PPPScreen, 'removed' | 'history'>;
  setPPPScreen: (screen: Exclude<PPPScreen, 'removed' | 'history'>) => void;
  sessionTab: SessionDetailTab;
  setSessionTab: (tab: SessionDetailTab) => void;
};

export const NavigationControlsContext = createContext<
  NavigationControls | undefined
>(undefined);
