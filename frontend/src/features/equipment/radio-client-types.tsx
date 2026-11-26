export type RadioMetric = {
  label?: string;
  name: string;
  value: number;
  unit: string;
  direction: string;
  perspective: string;
  device_id: string;
  interface: string;
  observed_at: string;
  quality: string;
  best?: number;
  worst?: number;
};
export type RadioClient = {
  counters?: Record<string, string>;
  login?: string;
  origin?: string;
  creating?: boolean;
  creating_stage?: number;
  cpe_id?: string;
  cpe_model?: string;
  session?: {
    concentrator_id: string;
    observation_id: string;
    row_id: string;
    client?: string;
    address?: string;
  };
  mac: string;
  name: string;
  interface: string;
  bssid: string;
  wireless_uptime?: string;
  last_ip?: string;
  last_activity?: string;
  metrics: RadioMetric[];
};
