import {
  TerminalClose,
  TerminalNext,
  TerminalOpen,
  TerminalPing,
  TerminalSend,
} from '../../../wailsjs/infradesktop/internal/adapters/presentation/app';
import type { SessionIdentity } from '../../shared/session-identity';

export type TerminalInfo = {
  name: string;
  address: string;
  port: number;
  user: string;
  version: string;
  credential: string;
};

export type ConsoleEvent = {
  kind: 'output' | 'ready' | 'idle' | 'active' | 'ended';
  code?: string;
  data?: string;
  info?: TerminalInfo;
};

export type PingTarget = {
  device: string;
  revision?: number;
  observation?: string;
  row?: string;
  ap?: string;
  session?: SessionIdentity;
};

type OpenResult = { code: string; id?: string };

type ConsoleInput =
  | { kind: 'input'; data: string }
  | { kind: 'resize'; columns: number; rows: number }
  | { kind: 'continue' | 'stop' };

export const consoleAPI = {
  open: (
    profile: string,
    activation: string,
    device: string,
    user = '',
    password = '',
  ) =>
    TerminalOpen(
      profile,
      activation,
      device,
      user,
      password,
    ) as Promise<OpenResult>,
  ping: (profile: string, activation: string, target: PingTarget) =>
    TerminalPing(profile, activation, target) as Promise<OpenResult>,
  next: (id: string) => TerminalNext(id) as Promise<ConsoleEvent>,
  send: (id: string, input: ConsoleInput) => TerminalSend(id, input),
  close: (id: string) => TerminalClose(id),
};
