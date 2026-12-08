import { expect, it } from 'vitest';
import { mapNetworkServiceError } from './network-service-model';

it.each([
  [
    'COLLECTOR_ACTIVE',
    'Esta conta já tem um coletor ativo no Serviço de Rede. Revogue o coletor antigo na plataforma e tente de novo com o mesmo convite.',
  ],
  [
    'ENROLL_RATE_LIMITED',
    'Muitas tentativas de vínculo. Aguarde um minuto e tente de novo.',
  ],
  [
    'ENROLL_UNREACHABLE',
    'O coletor não alcançou este endereço. Confira o endereço e, no ambiente de desenvolvimento, o túnel.',
  ],
])('maps %s to the enrollment message', (code, message) => {
  expect(mapNetworkServiceError(code)).toBe(message);
});
