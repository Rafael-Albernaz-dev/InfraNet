import { useState, type ReactNode } from 'react';
import type { PPPScreen } from '../../platform/wails/ppp-catalog';
import { PPPMenuNavigation } from './ppp-menu-navigation';
type ManagedPPPScreen = Exclude<PPPScreen, 'removed' | 'history'>;

export function PPPMenuProvider({
  children,
  navigate,
  onHistory,
  screen: controlledScreen,
  onScreenChange,
}: {
  children: ReactNode;
  navigate?: () => void;
  onHistory?: () => void;
  screen?: ManagedPPPScreen;
  onScreenChange?: (screen: ManagedPPPScreen) => void;
}) {
  const [localScreen, setLocalScreen] = useState<PPPScreen>('sessions');
  const screen = controlledScreen ?? localScreen;
  const applyScreen = (next: PPPScreen) => {
    if (next === 'history' && onHistory) {
      onHistory();
      return;
    }
    setLocalScreen(next);
    if (next !== 'history' && next !== 'removed') {
      onScreenChange?.(next);
    }
  };
  return (
    <PPPMenuNavigation.Provider
      value={{
        screen,
        setScreen: applyScreen,
        open: (next) => {
          applyScreen(next);
          if (!(next === 'history' && onHistory)) navigate?.();
        },
      }}
    >
      {children}
    </PPPMenuNavigation.Provider>
  );
}
