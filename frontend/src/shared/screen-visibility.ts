import { createContext, useContext } from 'react';

export const ScreenVisibility = createContext(true);

export function useScreenActive() {
  return useContext(ScreenVisibility);
}
