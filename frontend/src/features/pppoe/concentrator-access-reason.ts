import { equipmentAccessFailure } from '../equipment/equipment-access-state';
import type { Device } from '../equipment/equipment-api';
import { RadioRoles } from '../equipment/radio-contract';

export function concentratorBlockReason(device: Device, blocked: boolean) {
  const failure = equipmentAccessFailure(device);
  if (failure) {
    const subject =
      device.role === RadioRoles.ap || device.role === 'edge'
        ? 'equipamento'
        : 'concentrador';
    return `Sem acesso ao ${subject}: ${failure.cause}.`;
  }
  if (!device.active) return 'Equipamento inativo.';
  if (!device.credential_id) return 'Selecione uma credencial em Acesso.';
  if (!device.fingerprint) return 'Confirme a chave SSH em Acesso.';
  if (blocked) return 'A leitura está indisponível agora.';
  return '';
}
