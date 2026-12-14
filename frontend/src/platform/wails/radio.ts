import { completeRadioIndex, completeRadioTable } from './stored-table-pages';
import {
  GetInterfaceAPs,
  SetInterfaceAPs,
  GetEnlace,
  ConfirmEnlaceAP,
  CancelRadio,
  CancelRadioOperation,
  ConfirmRadioFamily,
  ConfirmRadioLink,
  DropRadioLink,
  GetRadio,
  GetAPStationSignals,
  GetRadioIndexPage,
  GetRadioLink,
  RadioStatus,
  StartRadio,
  SwitchRadioLogin,
} from '../../../wailsjs/infradesktop/internal/adapters/presentation/app';
import type * as equipment from '../../../wailsjs/infradesktop/internal/modules/equipment/models';
import type { EnlaceEntry } from '../../features/equipment/session-navigation';
import type {
  RadioResult,
  RadioInput,
  RadioLinkChoice,
} from '../../features/equipment/radio-api';
// Aridade fixada pelo método Go do binding; a tupla rotulada documenta cada posição.
type LinkChoiceArgs = [
  profile: string,
  activation: string,
  device: string,
  observation: string,
  row: string,
  operation: string,
  choice: RadioLinkChoice,
];
export type RadioLinkChange = {
  scope?: string;
  deactivate?: boolean;
  operation_id: string;
  revision: number;
  pair: equipment.LinkBlock;
};
export const radioAPI = {
  apStationSignals: (
    profile: string,
    activation: string,
    stations: import('./pppoe-types').APStation[],
  ): Promise<RadioResult> =>
    GetAPStationSignals(
      profile,
      activation,
      stations,
    ) as unknown as Promise<RadioResult>,
  interfaceAPs: (p: string, a: string): Promise<RadioResult> =>
    GetInterfaceAPs(p, a) as unknown as Promise<RadioResult>,
  setInterfaceAPs: (
    p: string,
    a: string,
    input: Partial<RadioInput>,
  ): Promise<RadioResult> =>
    SetInterfaceAPs(
      p,
      a,
      input as equipment.RadioInput,
    ) as unknown as Promise<RadioResult>,
  enlace: (
    p: string,
    a: string,
    {
      enlace_entry,
      ...input
    }: Partial<RadioInput> & { enlace_entry?: EnlaceEntry },
  ): Promise<RadioResult> =>
    GetEnlace(
      p,
      a,
      input as equipment.RadioInput,
      enlace_entry || '',
    ) as unknown as Promise<RadioResult>,
  confirmEnlace: (
    p: string,
    a: string,
    input: Partial<RadioInput>,
  ): Promise<RadioResult> =>
    ConfirmEnlaceAP(
      p,
      a,
      input as equipment.RadioInput,
    ) as unknown as Promise<RadioResult>,
  indexPage: async (
    ...args: Parameters<typeof GetRadioIndexPage>
  ): Promise<RadioResult> =>
    completeRadioIndex(
      (await GetRadioIndexPage(...args)) as unknown as RadioResult,
      (offset) =>
        GetRadioIndexPage(
          args[0],
          args[1],
          args[2],
          args[3],
          args[4],
          offset,
        ) as unknown as Promise<RadioResult>,
    ),
  firstPage: (p: string, a: string, device: string): Promise<RadioResult> =>
    GetRadio(p, a, device, '', 0) as unknown as Promise<RadioResult>,
  current: (
    p: string,
    a: string,
    d: string,
    r = '',
    offset = 0,
  ): Promise<RadioResult> =>
    (GetRadio(p, a, d, r, offset) as unknown as Promise<RadioResult>).then(
      (first) =>
        completeRadioTable(
          first,
          (id, next) =>
            GetRadio(p, a, d, id, next) as unknown as Promise<RadioResult>,
        ).then((full) =>
          completeRadioIndex(
            full,
            (next) =>
              GetRadio(p, a, d, r, next) as unknown as Promise<RadioResult>,
          ),
        ),
    ),
  start: (p: string, a: string, input: RadioInput): Promise<RadioResult> =>
    StartRadio(
      p,
      a,
      input as equipment.RadioInput,
    ) as unknown as Promise<RadioResult>,
  status: (
    p: string,
    a: string,
    j: string,
    r = '',
    offset = 0,
  ): Promise<RadioResult> =>
    (RadioStatus(p, a, j, r, offset) as unknown as Promise<RadioResult>).then(
      (first) =>
        completeRadioTable(
          first,
          (id, next) =>
            RadioStatus(p, a, j, id, next) as unknown as Promise<RadioResult>,
        ).then((full) =>
          completeRadioIndex(
            full,
            (next) =>
              RadioStatus(p, a, j, r, next) as unknown as Promise<RadioResult>,
          ),
        ),
    ),
  cancel: (p: string, a: string, j: string): Promise<RadioResult> =>
    CancelRadio(p, a, j) as unknown as Promise<RadioResult>,
  cancelOperation: (
    p: string,
    a: string,
    d: string,
    o: string,
  ): Promise<RadioResult> =>
    CancelRadioOperation(p, a, d, o) as unknown as Promise<RadioResult>,
  confirmFamily: ConfirmRadioFamily as unknown as (
    ...args: Parameters<typeof ConfirmRadioFamily>
  ) => Promise<RadioResult>,
  link: (
    p: string,
    a: string,
    d: string,
    o: string,
    row: string,
  ): Promise<RadioResult> =>
    (GetRadioLink(p, a, d, o, row) as unknown as Promise<RadioResult>).then(
      (first) =>
        completeRadioIndex(
          first,
          (offset) =>
            GetRadioIndexPage(
              p,
              a,
              d,
              o,
              row,
              offset,
            ) as unknown as Promise<RadioResult>,
        ),
    ),
  confirmLink: (
    ...[p, a, d, o, row, operation, choice]: LinkChoiceArgs
  ): Promise<RadioResult> =>
    ConfirmRadioLink(
      p,
      a,
      d,
      o,
      row,
      operation,
      choice as equipment.RadioLinkChoice,
    ) as unknown as Promise<RadioResult>,
  dropLink: (
    p: string,
    a: string,
    input: RadioLinkChange,
  ): Promise<RadioResult> =>
    DropRadioLink(
      p,
      a,
      input as equipment.CPEUnlink,
    ) as unknown as Promise<RadioResult>,
  switchLogin: (
    p: string,
    a: string,
    source: { device_id: string; observation_id: string; row_id: string },
    unlink: RadioLinkChange,
  ): Promise<RadioResult> =>
    SwitchRadioLogin(p, a, {
      ...source,
      unlink,
    } as equipment.RadioInput) as unknown as Promise<RadioResult>,
};
