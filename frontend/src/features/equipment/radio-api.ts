import type { SessionIdentity } from '../../shared/session-identity';
import type { RadioClient, RadioMetric } from './radio-client-types';
export { radioAPI } from '../../platform/wails/presentation';
export type { RadioClient, RadioMetric } from './radio-client-types';
export type RadioInterface = {
  had_clients?: boolean;
  power_metrics?: RadioMetric[];
  name: string;
  master?: string;
  ssid?: string;
  bssid: string;
  band?: string;
  configured_width?: string;
  channel?: string;
  power?: string;
  clients?: number;
  metrics: RadioMetric[];
};
export type RadioReading = {
  registration_at?: string;
  failure?: { reason: string; bytes: number };
  model?: string;
  manufacturer?: string;
  driver_reason?: string;
  mode?: string;
  network_mode?: string;
  source?: string;
  wireless_protocol?: string;
  scope?: string;
  cpu_before_during_after?: number[];
  device_name?: string;
  address?: string;
  id: string;
  device_id: string;
  family: string;
  version: string;
  perspective: string;
  observed_at: string;
  compatible: boolean;
  revision: number;
  credential_revision: number;
  connection: string;
  ssh_legacy?: string[];
  ssh_negotiated?: string[];
  interfaces: RadioInterface[];
  clients: RadioClient[];
  metrics: RadioMetric[];
  wireless_uptime?: string;
  device_uptime?: string;
  ap_bssid?: string;
  lan?: string;
  wireless_mac?: string;
  seconds: number;
  command_seconds?: number;
  had_clients: boolean;
};
export type RadioProfile = {
  device_id: string;
  family: string;
  confirmed: boolean;
  warning: number;
  critical: number;
};
export type RadioLinkChoice = {
  credential_id?: string;
  cpe_id: string;
  ap_id: string;
  mac: string;
  interface: string;
  bssid: string;
  evidence: string;
  origin: string;
};
export type RadioLink = RadioLinkChoice & {
  ppp_interface?: string;
  concentrator_id: string;
  scope: string;
  login: string;
  confirmed_at: string;
  confirmed_now: boolean;
};
export type RadioTiming = { command_seconds: number; path_seconds: number };
export type RadioCost = {
  ap_only?: boolean;
  series?: {
    observed_at: string;
    cpu: number[];
    ap_command_seconds: number;
    cpe_command_seconds: number;
    icmp_rtt_ms: number[];
    reason: string;
  }[];
  measurements?: { ap: RadioTiming; cpe: RadioTiming; seconds: number }[];
  ping_baseline_ms?: number;
  ping_limit_ms?: number;
  cpu_baseline?: number;
  samples: number[];
  p95_seconds: number;
  interval_seconds: number;
  enabled: boolean;
  reason: string;
};
export type InterfaceAPs = {
  concentrator_name?: string;
  service?: string;
  concentrator_id: string;
  interface: string;
  ap_ids: string[];
};
export type EnlaceView = {
  station_signal?: import('../../platform/wails/pppoe-types').APStationSignal;
  live_station_signal?: import('../../platform/wails/pppoe-types').APStationSignal;
  station?: RadioClient;
  station_observed_at?: string;
  mac?: string;
  state: string;
  stage: number;
  interface: string;
  login: string;
  address: string;
  ap_ids: string[] | null;
  choices?: { ap_id: string; name: string; signal: string }[];
  failed?: string[];
  reason?: string;
  link?: RadioLink;
};
export type APMapMove = {
  ap_id: string;
  concentrator_id: string;
  from_interface: string;
  to_interface: string;
  revision: number;
  operation_id?: string;
};

export type APMapDivergence = APMapMove & { matching: number; total: number };

export type CPEBindStage =
  'ap_registration' | 'cpe_read' | 'wlan_check' | 'save_link';

export type VLANSuggestion = { ap_id: string; name: string; count: number };

export type APConcentrator = {
  id: string;
  name: string;
  linked_sessions: number;
};

export type RadioView = {
  ap_station_signals?: import('../../platform/wails/pppoe-types').APStationSignal[];
  ap_concentrators?: APConcentrator[];
  vlan_suggestions?: Record<string, VLANSuggestion>;
  ap_map_divergence?: APMapDivergence;
  enlace?: EnlaceView;
  interface_aps?: InterfaceAPs[];
  index?: {
    total?: number;
    offset?: number;
    next_offset?: number;
    more?: boolean;
    observed_at: string;
    complete: boolean;
    targets: Record<string, string>;
    labels?: Record<string, string>;
  };
  proposal?: {
    ap_name: string;
    ap_address: string;
    credential_alias: string;
    choice: RadioLinkChoice;
    address: string;
    family: string;
    credential_id: string;
  };
  match_reason?: string;
  cpe_note?: string;
  reading?: RadioReading;
  failure?: RadioReading['failure'];
  cpe_reading?: RadioReading;
  profile?: RadioProfile;
  link?: RadioLink;
  suggestions?: RadioLink[];
  cost?: RadioCost;
  ap_code?: string;
  cpe_code?: string;
  job?: {
    id: string;
    state: string;
    code: string;
    cpe_bind_stage?: string;
  };
  total: number;
  more: boolean;
  next_offset: number;
};
export type RadioResult = {
  code: string;
  profile_id: string;
  activation_id: string;
  data?: RadioView;
};
export type RadioInput = {
  session_identity?: SessionIdentity;
  map_move?: APMapMove;
  bind?: {
    ap_id: string;
    mac?: string;
    interface?: string;
    address: string;
    credential_id: string;
    refused_job_id?: string;
  };
  interface?: string;
  ap_ids?: string[];
  confirm_ap?: string;
  device_id: string;
  revision: number;
  operation_id: string;
  family?: string;
  mode: string;
  observation_id?: string;
  row_id?: string;
};
