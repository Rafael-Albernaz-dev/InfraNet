import {
  CollectorAcknowledgeInstall,
  CollectorBeginInstall,
  CollectorChangeUser,
  CollectorClearInvite,
  CollectorConfigure,
  CollectorContact,
  CollectorCreateLocal,
  CollectorFinishPassword,
  CollectorHealth,
  CollectorInstallProgress,
  CollectorInvite,
  CollectorJoin,
  CollectorLoginCompany,
  CollectorMigrate,
  CollectorPreviewInvite,
  CollectorReadInvite,
  CollectorRevokeMachine,
  CollectorSaveInvite,
  CollectorServerIdentity,
  CollectorStatus,
  CollectorTest,
  CollectorUseExisting,
  CollectorUsers,
} from '../../../wailsjs/infradesktop/internal/adapters/presentation/app';
import type { Result } from './access';
import type {
  CollectorExistingRequest,
  CollectorInstallRequest,
} from '../../../wailsjs/infradesktop/internal/adapters/presentation/models';
export type { CollectorInstallRequest };

export type CollectorStatus = {
  code: string;
  host: string;
  selected: boolean;
  connected: boolean;
  migration_open: boolean;
  last_response: string;
  migrated_at: string;
  version: string;
  equipment_count: number;
  collection_age: number;
  machine_name?: string;
  fingerprint?: string;
  company_name?: string;
  other_companies?: number;
  update_available?: boolean;
};

export type CollectorRole = 'admin' | 'technician';
export type CollectorUser = {
  Name: string;
  Role: CollectorRole;
  Disabled: boolean;
  InviteUntil: string;
  LastAccess: string;
  MachineCount: number;
  NeedsMachineInvite?: boolean;
};

export type CollectorMachine = {
  ID: string;
  Name: string;
  User: string;
  RegisteredAt: string;
  LastAccess: string;
  UserDisabled: boolean;
  Current?: boolean;
};

export type CollectorAction =
  | 'invite-renew'
  | 'invite-cancel'
  | 'user-disable'
  | 'user-enable'
  | 'user-reset';

type CollectorUserResult = {
  code: string;
  verification_code?: string;
  data?: {
    invite?: string;
    provisional?: string;
    users?: CollectorUser[];
    machines?: CollectorMachine[];
  };
};

export type CollectorCoverageWindow = {
  expected: number;
  found: number;
  successes: number;
  gaps: number;
};

export type CollectorServerResources = {
  cpu_percent: number;
  memory_bytes: number;
  db_bytes: number;
  disk_free_bytes: number;
};

export type CollectorDeviceReadHealth = {
  device_id: string;
  name: string;
  role: string;
  status: 'ok' | 'failing' | 'no_access' | 'offline' | 'ping_only';
  last_read_at: string;
  success_24h_pct: number;
  has_success_24h: boolean;
  ping_only: boolean;
  gaps_24h: number;
  has_gaps_24h: boolean;
  common_error: string;
  common_error_count: number;
  common_error_window: string;
  slowest_ms: number;
};

export type CollectorReadHealth = {
  measured_at: string;
  ping_24h: CollectorCoverageWindow;
  metric_24h: CollectorCoverageWindow;
  explained_gaps: number;
  failing_count: number;
  no_access_count: number;
  offline_count: number;
  queue_pending: number;
  slowest_ms: number;
  slowest_device: string;
  server: CollectorServerResources;
  devices: CollectorDeviceReadHealth[];
};

export type CollectorReadHealthResult = {
  code: string;
  health?: CollectorReadHealth;
};

export const collectorAPI = {
  contact: CollectorContact,
  acknowledgeInstall: CollectorAcknowledgeInstall,
  serverIdentity: CollectorServerIdentity,
  beginInstall: CollectorBeginInstall,
  installProgress: CollectorInstallProgress,
  useExisting: CollectorUseExisting as (
    request: CollectorExistingRequest,
  ) => Promise<Result>,
  createLocal: CollectorCreateLocal as (company: string) => Promise<Result>,
  loginCompany: CollectorLoginCompany as (
    id: string,
    name: string,
    password: string,
    remember: boolean,
  ) => Promise<Result>,
  previewInvite: CollectorPreviewInvite,
  readInvite: CollectorReadInvite,
  status: CollectorStatus as () => Promise<CollectorStatus>,
  health: CollectorHealth as () => Promise<CollectorReadHealthResult>,
  test: CollectorTest as (host: string) => Promise<CollectorStatus>,
  configure: CollectorConfigure as (
    host: string,
    remote: boolean,
  ) => Promise<CollectorStatus>,
  migrate: CollectorMigrate as () => Promise<CollectorStatus>,
  clearInvite: CollectorClearInvite as () => Promise<void>,
  saveInvite: CollectorSaveInvite as () => Promise<string>,
  users: CollectorUsers as () => Promise<CollectorUserResult>,
  invite: CollectorInvite as (
    name: string,
    role: CollectorRole,
  ) => Promise<CollectorUserResult>,
  changeUser: CollectorChangeUser as (
    action: CollectorAction,
    user: string,
  ) => Promise<CollectorUserResult>,
  revokeMachine: CollectorRevokeMachine as (
    id: string,
  ) => Promise<CollectorUserResult>,
  join: CollectorJoin as (
    host: string,
    code: string,
    password: string,
  ) => Promise<Result>,
  finishPassword: CollectorFinishPassword as (
    password: string,
  ) => Promise<Result>,
};
