import type { Device } from '../equipment/equipment-api';
import type { RadioReading } from '../equipment/radio-api';
import type { LinkedSessionTarget } from '../pppoe/linked-session-navigation';
export type RadioEquipmentProps = {
  profile: string;
  activation: string;
  device: Device;
  blocked: boolean;
  onAccess?: () => void;
  onReading?: (reading: RadioReading | undefined) => void;
  devices?: Device[];
  openEquipment?: (id: string) => void;
  openSession?: (target: LinkedSessionTarget) => void;
  subTab?: string;
  onSubTab?: (next: string) => void;
};
