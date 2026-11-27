import {
  OpenConsoleWindow,
  ConsoleWindowData,
  WaitConsoleWindow,
  CloseConsoleWindow,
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

export type ConsoleWindowTarget = {
  device: string;
  name: string;
  user?: string;
  address?: string;
  via?: string;
  ping?: PingTarget;
};

type OpenResult = { code: string; id?: string };

type ConsoleInput =
  | { kind: 'input'; data: string }
  | { kind: 'resize'; columns: number; rows: number }
  | { kind: 'continue' | 'stop' };

export const consoleAPI = {
  openWindow: (
    profile: string,
    activation: string,
    target: ConsoleWindowTarget,
  ): Promise<OpenResult> => OpenConsoleWindow(profile, activation, target),
  windowData: (
    ticket: string,
    profile: string,
    activation: string,
  ): Promise<ConsoleWindowTarget | null> =>
    ConsoleWindowData(ticket, profile, activation),
  waitWindow: (ticket: string): Promise<void> => WaitConsoleWindow(ticket),
  closeWindow: (): Promise<void> => CloseConsoleWindow(),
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
