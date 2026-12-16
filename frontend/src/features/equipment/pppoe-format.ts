import type { PPInterval } from '../../platform/wails/pppoe-types';
import { routerDurationSeconds } from '../../shared/format/network-format-number';
const units = ['d', 'h', 'min', 's'];
type Presentation = 'cell' | 'header';

function sessionDuration(seconds: number, presentation: Presentation) {
  const values = [
    Math.floor(seconds / 86400),
    Math.floor(seconds / 3600) % 24,
    Math.floor(seconds / 60) % 60,
    Math.floor(seconds) % 60,
  ];
  const start = values.findIndex((value, index) => value > 0 || index === 3);
  const cellUnits = values[start + 1] ? 2 : 1;
  const count = presentation === 'header' ? 3 : cellUnits;
  return values
    .slice(start, start + count)
    .map((value, index) => value + ' ' + units[start + index])
    .join(' ');
}

export function formatPPUptime(
  value?: PPInterval | string,
  presentation: Presentation = 'cell',
): string {
  let seconds: number | undefined;
  if (typeof value === 'string') seconds = routerDurationSeconds(value);
  else if (value?.known && value.max >= value.min) seconds = value.min / 1e9;
  return seconds !== undefined && Number.isFinite(seconds) && seconds >= 0
    ? sessionDuration(seconds, presentation)
    : 'Não informado nesta leitura';
}
