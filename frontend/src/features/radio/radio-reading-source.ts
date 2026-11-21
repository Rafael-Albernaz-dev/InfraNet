import type { RadioReading } from '../equipment/radio-api';
import { RadioFamilies } from '../equipment/radio-contract';

export function radioReadingSource(reading: RadioReading) {
  return reading.source === 'web' ? 'web (SSH desligado)' : 'SSH';
}

export function radioWebGuide(reading: RadioReading) {
  return reading.family === RadioFamilies.intelbrasWOM
    ? 'Sistema › Gerenciamento de Acesso › Liberado WAN e LAN'
    : 'SERVICES › SSH Server';
}
