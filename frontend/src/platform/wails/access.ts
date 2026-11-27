import {
  Status,
  Register,
  Login,
  Recover,
  ResetAccount,
  ChangePassword,
  Logout,
  CreateCompany,
  SelectCompany,
  SetTheme,
  SetInventoryColumns,
  RenewRecovery,
  CopyRecovery,
  AckRecovery,
  SaveRecovery,
  GetBrand,
  SaveBrand,
} from '../../../wailsjs/infradesktop/internal/adapters/presentation/app';
import type * as presentation from '../../../wailsjs/infradesktop/internal/adapters/presentation/models';
import type { Branding } from '../../features/access/desktop-model';
import type { WailsCompat } from './wails-compat';
export type Result = Omit<
  WailsCompat<presentation.Result>,
  'product_version'
> & { product_version?: string; error_reason?: string };
export const access: {
  status: () => Promise<Result>;
  register: (name: string, password: string) => Promise<Result>;
  login: (name: string, password: string, remember: boolean) => Promise<Result>;
  recover: (name: string, code: string, password: string) => Promise<Result>;
  resetAccount: (name: string, password: string) => Promise<Result>;
  changePassword: (current: string, next: string) => Promise<Result>;
  logout: () => Promise<Result>;
  createCompany: (name: string) => Promise<Result>;
  selectCompany: (id: string) => Promise<Result>;
  setTheme: (theme: string) => Promise<Result>;
  setColumns: (columns: string[]) => Promise<Result>;
  renewRecovery: (password: string, replacePending: boolean) => Promise<Result>;
  copyRecovery: () => Promise<string>;
  ackRecovery: () => Promise<Result>;
  saveRecovery: () => Promise<string>;
  getBrand: (profile: string, activation: string) => Promise<Result>;
  saveBrand: (
    profile: string,
    activation: string,
    brand: Branding,
  ) => Promise<Result>;
} = {
  status: Status as () => Promise<Result>,
  register: Register as (name: string, password: string) => Promise<Result>,
  login: Login as (
    name: string,
    password: string,
    remember: boolean,
  ) => Promise<Result>,
  recover: Recover as (
    name: string,
    code: string,
    password: string,
  ) => Promise<Result>,
  resetAccount: ResetAccount as (
    name: string,
    password: string,
  ) => Promise<Result>,
  changePassword: ChangePassword as (
    current: string,
    next: string,
  ) => Promise<Result>,
  logout: Logout as () => Promise<Result>,
  createCompany: CreateCompany as (name: string) => Promise<Result>,
  selectCompany: SelectCompany as (id: string) => Promise<Result>,
  setTheme: SetTheme as (theme: string) => Promise<Result>,
  setColumns: SetInventoryColumns as (columns: string[]) => Promise<Result>,
  renewRecovery: RenewRecovery as (
    password: string,
    replacePending: boolean,
  ) => Promise<Result>,
  copyRecovery: CopyRecovery,
  ackRecovery: AckRecovery as () => Promise<Result>,
  saveRecovery: SaveRecovery,
  getBrand: GetBrand as (
    profile: string,
    activation: string,
  ) => Promise<Result>,
  saveBrand: (profile, activation, brand) =>
    SaveBrand(
      profile,
      activation,
      brand.name,
      brand.logo,
      brand.accent,
    ) as Promise<Result>,
};
