import type { RadioClient } from '../equipment/radio-api';

export type CPEBindTarget = {
  ap: string;
  apName: string;
  login: string;
  mac?: string;
  interface?: string;
  address: string;
  concentrator: string;
  observation: string;
  row: string;
};

export function cpeBindTarget(
  client: RadioClient,
  ap: string,
  apName: string,
): CPEBindTarget | undefined {
  if (!client.mac) return;
  return {
    ap,
    apName,
    login: client.login || '',
    mac: client.mac,
    interface: client.interface,
    address: client.session?.address || '',
    concentrator: client.session?.concentrator_id || ap,
    observation: client.session?.observation_id || '',
    row: client.session?.row_id || '',
  };
}
