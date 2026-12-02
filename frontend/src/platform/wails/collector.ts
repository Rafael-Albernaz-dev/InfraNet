import {
  CollectorAcknowledgeInstall,
  CollectorBeginInstall,
  CollectorChangeUser,
  CollectorClearInvite,
  CollectorConfigure,
  CollectorCreateLocal,
  CollectorFinishPassword,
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

export const collectorAPI = {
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
