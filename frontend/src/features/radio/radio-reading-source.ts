import type { RadioReading } from '../equipment/radio-api';
import { RadioFamilies } from '../equipment/radio-contract';

export function radioReadingSource(reading: RadioReading) {
  if (reading.source === 'web-https') return 'web (SSH desligado)';
  if (reading.source === 'web') return 'web, sem criptografia (SSH desligado)';
  return 'SSH';
}

export function isWebRadioReading(reading: RadioReading | undefined) {
  return reading?.source === 'web' || reading?.source === 'web-https';
}

export function radioWebGuide(reading: RadioReading) {
  return reading.family === RadioFamilies.intelbrasWOM
    ? 'Sistema › Gerenciamento de Acesso › Liberado WAN e LAN'
    : 'SERVICES › SSH Server';
}
