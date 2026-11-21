import { RadioCodes } from './radio-contract';
import type { Device } from './equipment-api';
import { equipmentPulseState } from './equipment-reading-format';

export const noAccessState = 'SEM ACESSO';
export const noAccessLabel = 'Sem acesso';
export const searchingState = 'PROCURANDO';
export const searchingLabel = 'Procurando';

const causes: Record<string, string> = {
  [RadioCodes.REMOTE_AUTH_FAILED]: 'senha recusada',
  TRUST_CHANGED: 'a chave SSH mudou',
  [RadioCodes.SSH_NEGOTIATION_FAILED]: 'criptografia não negociada',
  [RadioCodes.SSH_AUTH_METHOD_UNSUPPORTED]: 'não aceita login por senha',
};

export function equipmentAccessFailure(device: Device) {
  const failure = device.access_failure;
  if (!failure || !Object.hasOwn(causes, failure.code)) return;
  return { ...failure, cause: causes[failure.code] };
}

export function equipmentDisplayState(device: Device, now = Date.now()) {
  if (device.active && device.access_failure?.code === RadioCodes.CPE_SEARCHING)
    return searchingState;
  const pulse = equipmentPulseState(device, now);
  return pulse === 'ONLINE' && equipmentAccessFailure(device)
    ? noAccessState
    : pulse;
}

export function cpeIdentityMismatchLabel(device: Device) {
  const mismatch = device.access_failure?.identity_mismatch;
  if (mismatch === 'link')
    return 'Vínculo PPPoE incompatível com a identidade da CPE';
  return mismatch === 'mac'
    ? 'MAC WLAN diferente do guardado'
    : 'Chave SSH diferente da guardada';
}
