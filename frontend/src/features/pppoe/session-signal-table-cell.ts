import { createElement } from 'react';
import type { PPRow } from '../../platform/wails/pppoe-types';
import {
  savedSignal,
  type SignalColumn,
} from '../equipment/ap-station-signal-label';
import { SessionSignalValue } from './session-signal-cell';

export function sessionSignalCell(row: PPRow, side: SignalColumn) {
  return createElement(
    'td',
    {
      key: side,
      'data-number': savedSignal(row, side) ?? '',
      'data-value': '—',
    },
    createElement(SessionSignalValue, { row, side }),
  );
}
