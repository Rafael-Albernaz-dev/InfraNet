import { createContext } from 'react';
import type { RadioClient } from '../equipment/radio-api';

export type APClientTarget = {
  ap: string;
  mac: string;
  interface: string;
  observed?: RadioClient;
};

export const APClientRoute = createContext<
  ((target: APClientTarget) => void) | undefined
>(undefined);
