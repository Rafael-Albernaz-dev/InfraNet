import { expect, it } from 'vitest';
import {
  formatNetworkServiceHealthRow,
  formatNetworkServiceSituation,
  mapNetworkServiceError,
} from './network-service-model';

it.each([
  [
    'COLLECTOR_ACTIVE',
    'Esta conta já tem um coletor ativo no Serviço de Rede. Revogue o coletor antigo na plataforma e tente de novo com o mesmo token.',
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

it('shows a muted pending link in both the tab and collection health', () => {
  const status = { linked: true, state: 'VINCULADO', queue_size: 0 };
  const expected = {
    tone: 'muted',
    main: 'Vinculada · aguardando o primeiro envio',
    detail: '',
  };
  expect(formatNetworkServiceSituation(status, 0)).toEqual(expected);
  expect(formatNetworkServiceHealthRow(status, 0)).toEqual({
    tone: 'muted',
    main: 'Aguardando',
    lines: ['Vinculada', 'Primeiro envio em seguida'],
  });
});
