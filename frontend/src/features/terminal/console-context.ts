import { createContext } from 'react';
import type { PingScreenTarget } from './ping-screen';
import type { PingMeasurement } from '../../platform/wails/console';
import type { Device } from '../equipment/equipment-api';

export type ConsoleWorkspaceActions = {
  pick: () => void;
  terminal: (device: Pick<Device, 'id' | 'name'>, user?: string) => void;
  ping: (
    ping: PingScreenTarget,
    afterClose?: () => void,
    onMeasurement?: (sample: PingMeasurement) => void,
  ) => void;
};

export const ConsoleWorkspaceContext = createContext<
  ConsoleWorkspaceActions | undefined
>(undefined);
