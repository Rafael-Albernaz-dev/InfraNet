import type { Device } from '../equipment/equipment-api';
import { equipmentDisplayState } from '../equipment/equipment-access-state';
import { driverOwners } from '../equipment/equipment-role-options';
import {
  RadioCodes,
  RadioFamilies,
  RadioRoles,
} from '../equipment/radio-contract';

export function supportsTerminal(device: Device) {
  const family = device.radio_summary?.family || device.result?.family;
  return (
    (family &&
      [
        'v6',
        'v7',
        RadioFamilies.routerOSWirelessV6,
        RadioFamilies.airOSV6,
        RadioFamilies.intelbrasWOM,
      ].includes(family)) ||
    (!driverOwners[device.role || ''] &&
      ['concentrator', RadioRoles.ap, RadioRoles.cpe, RadioRoles.ptp].includes(
        device.role || '',
      ))
  );
}

export function terminalBlock(device: Device) {
  const failure = device.access_failure?.code || device.last_attempt?.code;
  if (failure === RadioCodes.TRUST_CHANGED)
    return 'A chave SSH mudou: confira em Acesso antes de conectar';
  if (device.transport === 'telnet') return 'Só Telnet: chega na etapa Telnet';
  if (
    device.radio_summary &&
    !device.fingerprint &&
    device.role === RadioRoles.cpe
  )
    return 'SSH desligado: a CPE é lida pela web';
  if (!device.credential_id) return 'Sem credencial cadastrada';
  if (!device.active || equipmentDisplayState(device) === 'OFFLINE')
    return 'Sem resposta agora';
  if (!device.fingerprint || !supportsTerminal(device))
    return 'SSH indisponível para este equipamento';
  return '';
}
