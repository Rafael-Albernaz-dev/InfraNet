import { createContext, useContext } from 'react';

export const ScreenVisibility = createContext(true);
export const ScreenPreload = createContext(false);

export function useScreenActive() {
  return useContext(ScreenVisibility);
}

export function useScreenPreload() {
  return useContext(ScreenPreload);
}
