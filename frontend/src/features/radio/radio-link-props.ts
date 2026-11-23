import type { SessionIdentity } from '../../shared/session-identity';
import type { Device } from '../equipment/equipment-api';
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
  onOpenEquipment?: (deviceID: string) => void;
};
