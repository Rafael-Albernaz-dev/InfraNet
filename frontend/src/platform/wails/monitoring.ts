import {
  MonitoringAPCapacity,
  MonitoringAvailability,
  MonitoringInterfaces,
  MonitoringLogAnalysis,
  MonitoringSeries,
} from '../../../wailsjs/infradesktop/internal/adapters/presentation/app';

export type MonitoringWindow = '10m' | '1h' | '24h' | '7d' | '30d';

export type MonitoringSeriesKind =
  | 'sessions'
  | 'traffic'
  | 'interface'
  | 'latency'
  | 'cpu'
  | 'mem'
  | 'temp'
  | 'volt'
  | 'ap_clients'
  | 'ap_signal'
  | 'ap_traffic'
  | 'ap_capacity';

export type MonitoringBucketPoint = {
  at: number;
  min?: number;
  avg?: number;
  max?: number;
  min2?: number;
  avg2?: number;
  max2?: number;
  samples: number;
  gap?: boolean;
  drop?: boolean;
};

export type MonitoringSeriesStats = {
  now?: number;
  avg?: number;
  p95?: number;
  max?: number;
  min?: number;
  gaps: number;
  now2?: number;
  avg2?: number;
  p952?: number;
  max2?: number;
};

export type MonitoringEventMarker = {
  at: number;
  kind: string;
  label: string;
  detail: string;
};

export type MonitoringSeriesData = {
  device_id: string;
  kind: MonitoringSeriesKind;
  window: MonitoringWindow;
  step_sec: number;
  interface?: string;
  link_speed_mbps?: number;
  points: MonitoringBucketPoint[];
  stats: MonitoringSeriesStats;
  markers: MonitoringEventMarker[];
  supported: boolean;
  unsupported_reason?: string;
  pruned_at?: number;
  oldest_kept?: number;
};

export type MonitoringInterfaceRow = {
  name: string;
  kind?: string;
  is_uplink: boolean;
  running?: boolean;
  disabled?: boolean;
  speed_mbps?: number;
  rx_now_mbps?: number;
  tx_now_mbps?: number;
  rx_avg_24h_mbps?: number;
  tx_avg_24h_mbps?: number;
  peak_24h_mbps?: number;
  peak_usage_pct?: number;
  errors_24h: number;
};

export type MonitoringInterfacesData = {
  device_id: string;
  uplink?: string;
  interfaces: MonitoringInterfaceRow[];
  supported: boolean;
  unsupported_reason?: string;
};

export type MonitoringAvailabilityData = {
  device_id: string;
  uptime_7d_pct?: number;
  uptime_30d_pct?: number;
  loss_24h_pct?: number;
  longest_outage_sec?: number;
  longest_outage_at?: string;
};

export type MonitoringAPClientAirtime = {
  login?: string;
  mac: string;
  interface: string;
  cpe_id?: string;
  signal_dbm?: number;
  ccq_pct?: number;
  tx_mod_mbps?: number;
  rx_mod_mbps?: number;
  peak_24h_mbps?: number;
  airtime_pct?: number;
  online: boolean;
  concentrator_id?: string;
  observation_id?: string;
};

export type MonitoringAPCapacityData = {
  device_id: string;
  throughput_now_mbps?: number;
  throughput_p95_mbps?: number;
  capacity_est_mbps?: number;
  peak_usage_pct?: number;
  airtime_pct?: number;
  clients_now: number;
  headroom_clients?: number;
  channel_width_mhz: number;
  efficiency: number;
  clients: MonitoringAPClientAirtime[];
  supported: boolean;
  unsupported_reason?: string;
};

export type MonitoringLogCategoryTotal = {
  key: string;
  label: string;
  token: string;
  total: number;
};

export type MonitoringLogBarBucket = {
  at: number;
  label: string;
  counts: Record<string, number>;
  total: number;
};

export type MonitoringLogPeakRow = {
  when: string;
  from_unix: number;
  to_unix: number;
  category: string;
  cat_label: string;
  count: number;
  normal_avg: number;
  top_sample: string;
};

export type MonitoringLogRecurrenceRow = {
  pattern: string;
  category: string;
  cat_label: string;
  count: number;
  first_at: string;
  last_at: string;
};

export type MonitoringLogLoginFailureRow = {
  source: string;
  user: string;
  via: string;
  count_24h: number;
  last_at: string;
};

export type MonitoringLogCPEDisconnectRow = {
  reason: string;
  count_24h: number;
  cpe_count: number;
  worst_cpe: string;
  filter_key: string;
};

export type MonitoringLogAnalysisData = {
  device_id: string;
  period: '24h' | '7d' | '30d';
  categories: MonitoringLogCategoryTotal[];
  bars: MonitoringLogBarBucket[];
  peaks: MonitoringLogPeakRow[];
  recurrences: MonitoringLogRecurrenceRow[];
  login_failures: MonitoringLogLoginFailureRow[];
  cpe_disconnects?: MonitoringLogCPEDisconnectRow[];
};

export type MonitoringEnvelope<T> = {
  code: string;
  profile_id: string;
  activation_id: string;
  data?: T;
};

export type MonitoringSeriesInput = {
  device_id: string;
  kind: MonitoringSeriesKind;
  window: MonitoringWindow;
  interface?: string;
  from_unix?: number;
  to_unix?: number;
};

export const monitoringSeriesAPI = {
  series: (
    profile: string,
    activation: string,
    input: MonitoringSeriesInput,
  ): Promise<MonitoringEnvelope<MonitoringSeriesData>> =>
    MonitoringSeries(
      profile,
      activation,
      input as Parameters<typeof MonitoringSeries>[2],
    ) as Promise<MonitoringEnvelope<MonitoringSeriesData>>,
  interfaces: (
    profile: string,
    activation: string,
    deviceId: string,
  ): Promise<MonitoringEnvelope<MonitoringInterfacesData>> =>
    MonitoringInterfaces(profile, activation, deviceId) as Promise<
      MonitoringEnvelope<MonitoringInterfacesData>
    >,
  availability: (
    profile: string,
    activation: string,
    deviceId: string,
  ): Promise<MonitoringEnvelope<MonitoringAvailabilityData>> =>
    MonitoringAvailability(profile, activation, deviceId) as Promise<
      MonitoringEnvelope<MonitoringAvailabilityData>
    >,
  apCapacity: (
    profile: string,
    activation: string,
    deviceId: string,
    span: MonitoringWindow,
  ): Promise<MonitoringEnvelope<MonitoringAPCapacityData>> =>
    MonitoringAPCapacity(profile, activation, deviceId, span) as Promise<
      MonitoringEnvelope<MonitoringAPCapacityData>
    >,
  logAnalysis: (
    profile: string,
    activation: string,
    deviceId: string,
    period: '24h' | '7d' | '30d',
  ): Promise<MonitoringEnvelope<MonitoringLogAnalysisData>> =>
    MonitoringLogAnalysis(profile, activation, deviceId, period) as Promise<
      MonitoringEnvelope<MonitoringLogAnalysisData>
    >,
};
