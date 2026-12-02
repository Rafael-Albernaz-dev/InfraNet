import {
  ListPPP,
  GetPPPSummary,
  ExportPPP,
} from '../../../wailsjs/infradesktop/internal/adapters/presentation/app';
import type * as equipment from '../../../wailsjs/infradesktop/internal/modules/equipment/models';
import { shareInFlight } from '../../shared/in-flight';
import type { PPResult, PPRow } from './pppoe-types';
export type PPPScreen =
  | 'sessions'
  | 'servers'
  | 'secrets'
  | 'profiles'
  | 'l2tp'
  | 'history'
  | 'removed';
export type PPPQuery = {
  screen: PPPScreen;
  search: string;
  filters: Record<string, string>;
  sort: string;
  desc: boolean;
  page_size: number;
};
export type PPPEntry = {
  ap_devices?: Record<string, string>;
  at?: string;
  aps?: string[];
  peak?: number;
  drop?: number;
  id: string;
  kind: string;
  name: string;
  device_id: string;
  concentrator: string;
  observation_id?: string;
  client?: string;
  service?: string;
  profile?: string;
  disabled?: boolean;
  invalid?: boolean;
  interface?: string;
  vlan?: number;
  mtu?: string;
  mru?: string;
  mrru?: string;
  authentication?: string;
  rate?: string;
  local_address?: string;
  remote_address?: string;
  ranges?: string;
  only_one?: string;
  caller_id?: string;
  last_logged_out?: string;
  last_caller_id?: string;
  last_disconnect_reason?: string;
  state?: string;
  blocked?: boolean;
  online: number;
  registrations: number;
  session?: PPRow;
};
export type PPPSummary = {
  wallet?: number;
  online: number;
  offline: number;
  never_seen?: number;
  blocked?: number;
  drops_today: number;
  plans: number;
  servers: number;
  invalid_servers: number;
  falling_servers: number;
  unlinked_servers: number;
};
const pendingSummary = shareInFlight<PPResult>();

export const pppCatalogAPI = {
  export: (p: string, a: string, format: 'csv' | 'json'): Promise<string> =>
    ExportPPP(p, a, format),
  list: (
    p: string,
    a: string,
    device: string,
    query: PPPQuery,
    cursor: string,
  ): Promise<PPResult> =>
    ListPPP(
      p,
      a,
      device,
      query as equipment.PPPQuery,
      cursor,
    ) as unknown as Promise<PPResult>,
  summary: (p: string, a: string, device: string): Promise<PPResult> =>
    pendingSummary(
      JSON.stringify([p, a, device]),
      () => GetPPPSummary(p, a, device) as unknown as Promise<PPResult>,
    ),
};
