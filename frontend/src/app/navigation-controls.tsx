import { createContext } from 'react';

export type EventsSubPage = 'general' | 'drops' | 'logs';

export type NavigationControls = {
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
};

export const NavigationControlsContext = createContext<
  NavigationControls | undefined
>(undefined);
