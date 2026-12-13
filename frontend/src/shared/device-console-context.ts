import { createContext } from 'react';

export type DeviceConsoleTarget = {
  id: string;
  name: string;
  address?: string;
};

export type DeviceConsoleActions = {
  ping: (device: DeviceConsoleTarget) => void;
  terminal: (device: DeviceConsoleTarget) => void;
};

export const DeviceConsoleContext = createContext<
  DeviceConsoleActions | undefined
>(undefined);
