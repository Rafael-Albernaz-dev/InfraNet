import { describe, expect, it } from 'vitest';
import { cpeSessionAddressState } from './radio-cpe-session-address';

describe('IP no vínculo da CPE', () => {
  it('sinaliza outro IP no resumo mesmo quando o modo ainda está ausente', () => {
    expect(cpeSessionAddressState('198.51.100.120', '198.51.100.121')).toBe(
      'mismatch',
    );
  });

  it('mostra o IP da sessão como pertencente ao roteador do cliente em Bridge', () => {
    expect(
      cpeSessionAddressState('198.51.100.120', '198.51.100.121', 'bridge'),
    ).toBe('customer-router');
  });

  it('só identifica o IP como o da CPE quando os endereços coincidem', () => {
    expect(
      cpeSessionAddressState('198.51.100.120', '198.51.100.120', 'router'),
    ).toBe('same-address');
    expect(cpeSessionAddressState('198.51.100.120', '', 'router')).toBe(
      'unavailable',
    );
  });
});
