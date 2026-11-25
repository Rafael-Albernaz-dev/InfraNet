import { useState, type ReactNode } from 'react';
import type { PPPScreen } from '../../platform/wails/ppp-catalog';
import { PPPMenuNavigation } from './ppp-menu-navigation';
export function PPPMenuProvider({
  children,
  navigate,
  onHistory,
}: {
  children: ReactNode;
  navigate?: () => void;
  onHistory?: () => void;
}) {
  const [screen, setScreen] = useState<PPPScreen>('sessions');
  return (
    <PPPMenuNavigation.Provider
      value={{
        screen,
        setScreen: (next) => {
          if (next === 'history' && onHistory) {
            onHistory();
            return;
          }
          setScreen(next);
        },
        open: (next) => {
          if (next === 'history' && onHistory) {
            onHistory();
            return;
          }
          setScreen(next);
          navigate?.();
        },
      }}
    >
      {children}
    </PPPMenuNavigation.Provider>
  );
}
