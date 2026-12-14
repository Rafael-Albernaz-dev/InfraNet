import type { SessionIdentity } from '../../shared/session-identity';
import type { Device } from '../equipment/equipment-api';
import type { EnlaceEntry } from '../equipment/session-navigation';
export type RadioLinkPanelProps = {
  refreshOnOpen?: boolean;
  profile: string;
  activation: string;
  device: Device;
  observation: string;
  row: string;
  identity?: SessionIdentity;
  pppoeUptime: string;
  blocked: boolean;
  compact?: boolean;
  enlaceEntry?: EnlaceEntry;
  onOpenEquipment?: (deviceID: string) => void;
  onOpenLink?: () => void;
};
