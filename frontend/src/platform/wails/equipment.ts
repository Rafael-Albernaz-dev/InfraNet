import {
  BulkUpdateEquipment,
  ListEquipmentPulsePolicies,
  RemoveEquipmentPulsePolicy,
  SetEquipmentPulsePolicy,
  RegistrationStatus,
  ConfirmRegistration,
  EquipmentGroups,
  CreateEquipmentGroup,
  RenameEquipmentGroup,
  DeleteEquipmentGroup,
  CancelQuery,
  ConfirmTrust,
  DeleteCredential,
  EnrollmentStatus,
  GetEquipment,
  InspectTrust,
  ListCredentials,
  ListEquipment,
  ListEquipmentFiltered,
  ListTrashedEquipment,
  EquipmentCounters,
  PutCredential,
  QueryStatus,
  ResetTrust,
  RestoreEquipment,
  SaveEquipment,
  SetCredentialDefault,
  SetEquipmentActive,
  SetEquipmentNote,
  StartEquipmentMaintenance,
  StartQuery,
  EndEquipmentMaintenance,
  TrashEquipment,
} from '../../../wailsjs/infradesktop/internal/adapters/presentation/app';
import type * as equipment from '../../../wailsjs/infradesktop/internal/modules/equipment/models';
import type * as presentation from '../../../wailsjs/infradesktop/internal/adapters/presentation/models';
import { createInventoryBindings } from '../../features/inventory/inventory-bindings';
import type { EquipmentResult } from '../../features/inventory/inventory-import-types';
import type { DeviceHealth } from './pppoe-types';
import { shareInFlight } from '../../shared/in-flight';
import type { WailsCompat } from './wails-compat';
import type { PolicyCatalog, PolicyWrite } from './pulse-policy';
export type Observation = WailsCompat<equipment.Observation>;
type DeviceProjection = {
  config?: { at: string; unchanged: boolean };
  identity?: string;
  group_id?: string;
  group_path?: string;
  live?: {
    cpu?: number;
    clients?: number;
    uptime_seconds?: number;
    at?: string;
    fault: string;
  };
  monitoring?: DeviceHealth;
  monitoring_at?: string;
  role?: string;
  result?: Observation;
};
export type Device = Omit<
  WailsCompat<equipment.Device>,
  keyof DeviceProjection
> &
  DeviceProjection;

export type Credential = WailsCompat<equipment.Credential>;
export type Job = Omit<WailsCompat<equipment.Job>, 'result'> & {
  result?: Observation;
};
export type DeviceInput = Omit<
  WailsCompat<presentation.DeviceInput>,
  'role' | 'group_id'
> & { role?: string; group_id?: string };
type ConfirmTrustArgs = [
  profile: string,
  activation: string,
  id: string,
  operation: string,
  job: string,
  fingerprint: string,
  revision: number,
];
export type CredentialInput = WailsCompat<presentation.CredentialInput>;
const pendingEquipmentRead =
  shareInFlight<Awaited<ReturnType<typeof GetEquipment>>>();

function sharedList(...args: Parameters<typeof ListEquipment>) {
  return pendingEquipmentRead(JSON.stringify(['list', ...args]), () =>
    ListEquipment(...args),
  );
}

const equipmentBindings = {
  registrationStatus: RegistrationStatus,
  confirmRegistration: ConfirmRegistration,
  groups: EquipmentGroups,
  createGroup: CreateEquipmentGroup,
  renameGroup: RenameEquipmentGroup,
  deleteGroup: DeleteEquipmentGroup,
  ...createInventoryBindings(
    sharedList,
    (p, a, input) =>
      pendingEquipmentRead(JSON.stringify(['filtered', p, a, input]), () =>
        ListEquipmentFiltered(p, a, input as presentation.InventoryFilters),
      ),
    (p, a, o, input) =>
      BulkUpdateEquipment(p, a, o, input as equipment.BulkUpdate),
  ),
  enrollmentStatus: EnrollmentStatus,
  get: (p: string, a: string, id: string) =>
    pendingEquipmentRead(JSON.stringify(['device', p, a, id]), () =>
      GetEquipment(p, a, id),
    ),
  save: (profile: string, activation: string, input: DeviceInput) =>
    SaveEquipment(profile, activation, input as presentation.DeviceInput),
  active: SetEquipmentActive,
  setNote: SetEquipmentNote,
  startMaintenance: (
    profile: string,
    activation: string,
    input: {
      id: string;
      operation_id: string;
      revision: number;
      until: string;
      reason: string;
    },
  ) =>
    StartEquipmentMaintenance(
      profile,
      activation,
      input as presentation.MaintenanceInput,
    ),
  endMaintenance: EndEquipmentMaintenance,
  trash: TrashEquipment,
  restore: RestoreEquipment,
  listTrashed: ListTrashedEquipment,
  counters: EquipmentCounters,
  credentials: (p: string, a: string, cursor: number) =>
    pendingEquipmentRead(JSON.stringify(['credentials', p, a, cursor]), () =>
      ListCredentials(p, a, cursor),
    ),
  deleteCredential: DeleteCredential,
  setDefault: SetCredentialDefault,
  putCredential: (
    profile: string,
    activation: string,
    input: CredentialInput,
  ) =>
    PutCredential(profile, activation, input as presentation.CredentialInput),
  inspect: InspectTrust,
  confirm: (
    ...[
      profile,
      activation,
      id,
      operation,
      job,
      fingerprint,
      revision,
    ]: ConfirmTrustArgs
  ) =>
    ConfirmTrust(profile, activation, {
      id,
      operation_id: operation,
      job_id: job,
      fingerprint,
      revision,
    }),
  resetTrust: ResetTrust,
  start: StartQuery,
  status: QueryStatus,
  cancel: CancelQuery,
};
export const equipmentAPI = equipmentBindings as unknown as {
  [K in keyof typeof equipmentBindings]: (
    ...args: Parameters<(typeof equipmentBindings)[K]>
  ) => Promise<EquipmentResult>;
};

export const pulsePolicy = {
  list: async (profile: string, activation: string) => {
    const result = await ListEquipmentPulsePolicies(profile, activation);
    return {
      code: result.code,
      catalog: result.data?.pulse_policies as PolicyCatalog | undefined,
    };
  },
  write: (
    profile: string,
    activation: string,
    input: PolicyWrite,
    remove: boolean,
  ) =>
    (remove ? RemoveEquipmentPulsePolicy : SetEquipmentPulsePolicy)(
      profile,
      activation,
      { device_id: '', group_id: '', ...input },
    ),
};
