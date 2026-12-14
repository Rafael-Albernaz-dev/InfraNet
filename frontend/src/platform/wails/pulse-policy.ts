export type Policy = {
  ping_seconds: number;
  losses_to_offline: number;
  read_seconds: number;
};

export type PolicyTarget = { device_id?: string; group_id?: string };
type PolicyRecord = Policy & {
  revision: number;
  altered_at?: string;
  altered_by?: string;
};
export type PolicySource = {
  kind: 'device' | 'group' | 'company' | 'default';
  id?: string;
};
type PolicySources = Record<keyof Policy, PolicySource>;
export type PolicyDefault = {
  own: PolicyRecord;
  effective: Policy;
  sources: PolicySources;
};
export type PolicyOption = {
  target: PolicyTarget;
  name: string;
  path?: string;
  role?: string;
  inherited: Policy;
  revision: number;
  devices: number;
};
export type PolicyRule = PolicyOption & {
  policy: PolicyRecord;
  effective: Policy;
  in_use: number;
};
export type PolicyDevice = {
  id: string;
  name: string;
  group?: string;
  role: string;
  read_ssh: boolean;
  effective: Policy;
  sources: PolicySources;
};
export type PolicyCatalog = {
  read_at: string;
  default: PolicyDefault;
  rules: PolicyRule[];
  targets: PolicyOption[];
  devices: PolicyDevice[];
};
export type PolicyWrite = PolicyTarget & {
  revision: number;
  operation_id: string;
  policy: Policy;
};
