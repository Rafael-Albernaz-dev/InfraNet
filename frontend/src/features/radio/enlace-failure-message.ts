import { equipmentMessage } from '../equipment/equipment-api';

export function enlaceFailureMessage(code: string) {
  if (code === 'DEVICE_ADDRESS_INVALID')
    return 'A sessão não informou um endereço válido. Confira o endereço no concentrador.';
  if (code === 'INVALID_REQUEST' || code === 'DEVICE_NAME_INVALID')
    return 'A criação automática da CPE falhou. Confira os dados da sessão e use Vincular a CPE.';
  return equipmentMessage(code);
}
