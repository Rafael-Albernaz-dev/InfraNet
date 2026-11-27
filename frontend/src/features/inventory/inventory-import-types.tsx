import type {
  Credential,
  Device,
  Job,
} from '../../platform/wails/presentation';

export type ImportRow = {
  line: number;
  name: string;
  group?: string;
  group_id?: string;
  address: string;
  port: string;
  role: string;
  block: string;
  credential: string;
  ignored?: boolean;
};
export type ImportItem = {
  row: ImportRow;
  status: string;
  identity?: string;
  reason?: string;
  credential_id?: string;
};
export type EquipmentResult = {
  code: string;
  profile_id: string;
  activation_id: string;
  data?: {
    pulse_network?: string;
    pulse_network_since?: string;
    pulse_reason?: string;
    pulse_reason_interface?: string;
    pulse_online?: number;
    contact_code?: string;
    groups?: { id: string; parent_id: string; name: string }[];
    devices: Device[];
    credentials: Credential[];
    device?: Device;
    credential?: Credential;
    job?: Job;
    next_cursor: number;
    vault_available: boolean;
    total_devices?: number;
    trashed_count?: number;
    operation_state?: string;
    credential_defaults?: Record<string, string>;
    blocks?: string[];
    models?: string[];
    bulk_receipt?: { items: { id: string; revision: number }[] };
    import_items?: ImportItem[];
    import_receipt?: { created: number; ignored: number };
  };
};
