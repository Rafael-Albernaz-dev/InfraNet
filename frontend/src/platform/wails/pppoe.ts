import type { SessionIdentity } from '../../shared/session-identity';
import { completePPTable } from './stored-table-pages';
import { shareInFlight } from '../../shared/in-flight';
import {
  CancelPPPoECollection,
  CancelPPPoEDiagnostic,
  CancelPPPoERead,
  CancelPPPoEReadOperation,
  ComparePPPoE,
  DeletePPPoEReference,
  ExportPPPoE,
  ExportSessionHistory,
  ExportPPPoEOperational,
  GetDeviceMonitoring,
  GetPPPoECurrent,
  GetPPPoEDiagnostic,
  GetPPPoEObservation,
  GetPPPoESession,
  ListPPPoEDiagnostic,
  ListPPPoEReferences,
  ListPPPoESessions,
  PPPoECollectionStatus,
  PPPoEContextCounts,
  PPPoEDiagnosticStatus,
  PPPoEReadPage,
  PPPoEReadStatus,
  PPPoESessionHistory,
  SavePPPoEReference,
  StartPPPoECatalog,
  StartPPPoECollection,
  StartPPPoEPing,
  StartPPPoERadius,
  StartPPPoERead,
  StartAPPingWindow,
  StopPPPoETraffic,
} from '../../../wailsjs/infradesktop/internal/adapters/presentation/app';
import type * as equipment from '../../../wailsjs/infradesktop/internal/modules/equipment/models';
import type { PPQuery, PPResult } from './pppoe-types';
// Aridade fixada pelo método Go do binding; a tupla rotulada documenta cada posição.
type DiagnosticListArgs = [
  profile: string,
  activation: string,
  device: string,
  scope: string,
  observation: string,
  cursor: string,
  kind?: string,
];
type SessionListArgs = [
  profile: string,
  activation: string,
  device: string,
  observation: string,
  query: PPQuery,
  cursor: string,
];
type CompareArgs = [
  profile: string,
  activation: string,
  device: string,
  base: string,
  target: string,
  query: PPQuery,
  cursor: string,
];
const pdBindings = {
  catalog: StartPPPoECatalog,
  radius: StartPPPoERadius,
  ping: StartPPPoEPing,
  status: PPPoEDiagnosticStatus,
  cancel: CancelPPPoEDiagnostic,
  current: GetPPPoEDiagnostic,
  list: async (...[p, a, d, s, o, c, kind = '']: DiagnosticListArgs) =>
    completePPTable(
      (await ListPPPoEDiagnostic(
        p,
        a,
        d,
        s,
        o,
        c,
        kind,
      )) as unknown as PPResult,
      (next) =>
        ListPPPoEDiagnostic(
          p,
          a,
          d,
          s,
          o,
          next,
          kind,
        ) as unknown as Promise<PPResult>,
      'diagnostic_rows',
    ),
};
export const pppoeDiagnosticAPI = pdBindings as unknown as {
  [K in keyof typeof pdBindings]: (
    ...args: Parameters<(typeof pdBindings)[K]>
  ) => Promise<PPResult>;
};
const shareSessions =
  shareInFlight<Awaited<ReturnType<typeof ListPPPoESessions>>>();
const shareCurrent =
  shareInFlight<Awaited<ReturnType<typeof GetPPPoECurrent>>>();

function sessionPage(...[p, a, d, o, q, c]: SessionListArgs) {
  const query = { ...q, category: '' } as equipment.PPQuery;
  return shareSessions(JSON.stringify([p, a, d, o, query, c]), () =>
    ListPPPoESessions(p, a, d, o, query, c),
  );
}

const ppBindings = {
  history: (
    ...[p, a, d, login, reason, days, cursor, period = '']: [
      string,
      string,
      string,
      string,
      string,
      number,
      string,
      string?,
    ]
  ) => PPPoESessionHistory(p, a, d, { login, reason, days, period, cursor }),
  start: StartPPPoECollection,
  status: PPPoECollectionStatus,
  cancel: CancelPPPoECollection,
  current: (...args: Parameters<typeof GetPPPoECurrent>) =>
    shareCurrent(JSON.stringify(args), () => GetPPPoECurrent(...args)),
  observation: GetPPPoEObservation,
  list: sessionPage,
  detail: GetPPPoESession,
  groups: PPPoEContextCounts,
  save: SavePPPoEReference,
  references: ListPPPoEReferences,
  remove: DeletePPPoEReference,
  compare: async (...[p, a, d, b, t, q, c]: CompareArgs) => {
    const query = {
      category: q.category,
      state: q.state || '',
    } as equipment.PPQuery;
    return completePPTable(
      (await ComparePPPoE(p, a, d, b, t, query, c)) as unknown as PPResult,
      (next) =>
        ComparePPPoE(
          p,
          a,
          d,
          b,
          t,
          query,
          next,
        ) as unknown as Promise<PPResult>,
      'deltas',
    );
  },
};
export const pppoeAPI = {
  ...ppBindings,
  exportHistory: (
    ...args: Parameters<typeof ExportSessionHistory>
  ): Promise<string> => ExportSessionHistory(...args),
  export: (...args: Parameters<typeof ExportPPPoE>): Promise<string> =>
    ExportPPPoE(...args),
  exportOperational: (
    ...args: Parameters<typeof ExportPPPoEOperational>
  ): Promise<string> => ExportPPPoEOperational(...args),
} as unknown as {
  [K in keyof typeof ppBindings]: (
    ...args: Parameters<(typeof ppBindings)[K]>
  ) => Promise<PPResult>;
} & {
  exportHistory: (
    ...args: Parameters<typeof ExportSessionHistory>
  ) => Promise<string>;
  export: (...args: Parameters<typeof ExportPPPoE>) => Promise<string>;
  exportOperational: (
    ...args: Parameters<typeof ExportPPPoEOperational>
  ) => Promise<string>;
};
const readBindings = {
  start: StartPPPoERead,
  startAP: (
    profile: string,
    activation: string,
    input: {
      device_id: string;
      revision: number;
      operation_id: string;
      observation_id: string;
      row_ids: string[];
      ping_ap_id: string;
      session_identity?: SessionIdentity;
    },
  ) => StartAPPingWindow(profile, activation, input as equipment.PPInput),
  stop: StopPPPoETraffic,
  status: async (...args: Parameters<typeof PPPoEReadStatus>) => {
    const first = (await PPPoEReadStatus(...args)) as unknown as PPResult;
    if (
      (first.data?.job?.state !== 'SUCCEEDED' &&
        first.data?.read?.scope !== 'ping-window') ||
      first.data?.read?.scope === 'ppp-catalog'
    )
      return first;
    return completePPTable(
      first,
      (next) =>
        PPPoEReadPage(
          args[0],
          args[1],
          args[2],
          next,
        ) as unknown as Promise<PPResult>,
      'read',
    );
  },
  cancel: CancelPPPoERead,
  cancelOperation: CancelPPPoEReadOperation,
  page: async (...args: Parameters<typeof PPPoEReadPage>) =>
    completePPTable(
      (await PPPoEReadPage(...args)) as unknown as PPResult,
      (next) =>
        PPPoEReadPage(
          args[0],
          args[1],
          args[2],
          next,
        ) as unknown as Promise<PPResult>,
      'read',
    ),
};
export const pppoeReadAPI = readBindings as unknown as {
  [K in keyof typeof readBindings]: (
    ...args: Parameters<(typeof readBindings)[K]>
  ) => Promise<PPResult>;
};
export const deviceMonitoringAPI = {
  current: async (
    ...args: Parameters<typeof GetDeviceMonitoring>
  ): Promise<PPResult> =>
    completePPTable(
      (await GetDeviceMonitoring(...args)) as unknown as PPResult,
      (next) =>
        GetDeviceMonitoring(
          args[0],
          args[1],
          args[2],
          args[3],
          next,
        ) as unknown as Promise<PPResult>,
      'read',
    ),
};
