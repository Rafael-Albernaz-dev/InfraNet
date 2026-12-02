import {
  ListConfig,
  SaveConfig,
  CompareConfig,
  DownloadConfig,
} from '../../../wailsjs/infradesktop/internal/adapters/presentation/app';
import type { ConfigResult } from '../../features/equipment/config-types';
import { shareInFlight } from '../../shared/in-flight';

const pendingConfig = shareInFlight<ConfigResult>();

export const configAPI = {
  list: (p: string, a: string, d: string): Promise<ConfigResult> =>
    pendingConfig(
      JSON.stringify([p, a, d]),
      () => ListConfig(p, a, d) as Promise<ConfigResult>,
    ),
  save: (p: string, a: string, d: string): Promise<ConfigResult> =>
    SaveConfig(p, a, d) as Promise<ConfigResult>,
  compare: (
    p: string,
    a: string,
    d: string,
    v: string,
  ): Promise<ConfigResult> =>
    CompareConfig(p, a, d, v) as Promise<ConfigResult>,
  download: (
    p: string,
    a: string,
    d: string,
    v: string,
  ): Promise<ConfigResult> =>
    DownloadConfig(p, a, d, v, true) as Promise<ConfigResult>,
};
