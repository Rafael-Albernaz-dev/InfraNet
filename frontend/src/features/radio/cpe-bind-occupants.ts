import { RadioRoles } from '../equipment/radio-contract';
import { useCallback, useState } from 'react';
import { useScreenRead } from '../../shared/hooks/use-screen-read';
import { equipmentAPI, type Device } from '../equipment/equipment-api';

export function useBindOccupants(
  profile: string,
  activation: string,
  address: string,
  login: string,
) {
  const [devices, setDevices] = useState<Device[]>([]);
  const [doc, setDoc] = useState<Document>();
  const mount = useCallback((node: HTMLElement | null) => {
    if (node) setDoc(node.ownerDocument);
  }, []);
  useScreenRead({
    doc,
    enabled: Boolean(address.trim()),
    scope: JSON.stringify([profile, activation, address.trim()]),
    cadence: 10000,
    read: async (current) => {
      try {
        const result = await equipmentAPI.list(
          profile,
          activation,
          address.trim(),
          0,
          true,
          {
            role: RadioRoles.cpe,
            block: '',
            block_empty: false,
            model: '',
          },
        );
        if (!current()) return;
        if (
          result.code !== 'OK' ||
          result.profile_id !== profile ||
          result.activation_id !== activation
        ) {
          setDevices([]);
          return;
        }
        setDevices(result.data?.devices || []);
      } catch {
        if (current()) setDevices([]);
      }
    },
  });
  return {
    mount,
    ...describeOccupants(
      devices.filter(
        (d) => d.role === RadioRoles.cpe && d.address === address.trim(),
      ),
      address,
      login,
    ),
  };
}

function describeOccupants(devices: Device[], address: string, login: string) {
  const names = devices
    .map(
      (d) =>
        d.name +
        (d.cpe_login ? ' (login ' + d.cpe_login.login + ')' : ' (sem login)'),
    )
    .join(', ');
  const first = devices[0];
  if (!first) return {};
  const conflict =
    'O IP ' +
    address +
    ' está ocupado por ' +
    names +
    '. Confira o cadastro das CPEs.';
  if (devices.length > 1 || !first.active) return { conflict };
  const owner = first.cpe_login?.login;
  if (!owner || owner === login) return {};
  if (!login) return { conflict };
  return {
    conflict,
    notice:
      `Neste IP está a ${first.name}, cadastrada para ${owner}. ` +
      `Se esse login já saiu do IP e o AP, o caller-id e a WLAN confirmarem ${login}, a CPE passa para este login. ` +
      'A troca fica registrada no Histórico dos dois.',
  };
}
