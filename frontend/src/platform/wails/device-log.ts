import {
  ExportDeviceLog,
  ListDeviceLog,
  ReadDeviceLog,
} from '../../../wailsjs/infradesktop/internal/adapters/presentation/app';
import type * as equipment from '../../../wailsjs/infradesktop/internal/modules/equipment/models';

export type LogPeriod = '1h' | '24h' | '7d' | '30d' | '90d';

export type DeviceLogInput = {
  device_id?: string;
  category?: string;
  problems?: boolean;
  login?: string;
  period?: LogPeriod;
  from?: string;
  to?: string;
  offset?: number;
  limit?: number;
};

export type LogRow = {
  device_id?: string;
  device?: string;
  at: string;
  last_at: string;
  topics?: string;
  category: string;
  severity: string;
  message: string;
  event: string;
  repeat: number;
  own?: boolean;
};

export type DeviceLogView = {
  rows: LogRow[];
  total: number;
  more?: boolean;
  at?: string;
};

export type DeviceLogResult = {
  code: string;
  profile_id: string;
  activation_id: string;
  data?: DeviceLogView;
};

export const deviceLogAPI = {
  list: (
    profile: string,
    activation: string,
    input: DeviceLogInput,
  ): Promise<DeviceLogResult> =>
    ListDeviceLog(
      profile,
      activation,
      input as equipment.LogInput,
    ) as Promise<DeviceLogResult>,
  read: (
    profile: string,
    activation: string,
    deviceId: string,
  ): Promise<DeviceLogResult> =>
    ReadDeviceLog(profile, activation, deviceId) as Promise<DeviceLogResult>,
  export: (
    profile: string,
    activation: string,
    input: DeviceLogInput,
  ): Promise<string> =>
    ExportDeviceLog(profile, activation, input as equipment.LogInput),
};
