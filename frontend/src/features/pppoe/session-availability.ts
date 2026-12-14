import type { PPAvailabilityWindow } from '../../platform/wails/pppoe-types';
import { formatter } from '../../shared/format/network-format-number';

const percentage = formatter(1, 1);

export function formatSessionAvailability(period?: PPAvailabilityWindow) {
  if (!period) return { reason: 'Disponibilidade ainda não informada.' };
  if (period.no_base || period.percent === undefined)
    return {
      reason:
        'Sem base para calcular. É preciso ter histórico para um login válido e pelo menos 1 h observada.',
    };
  return { value: `${percentage.format(period.percent)} %` };
}
