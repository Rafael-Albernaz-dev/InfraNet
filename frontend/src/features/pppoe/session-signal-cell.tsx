import { useContext } from 'react';
import type { PPRow } from '../../platform/wails/pppoe-types';
import {
  sessionSignalLabel,
  type SignalColumn,
} from '../equipment/ap-station-signal-label';
import { useDisplayNow } from '../equipment/equipment-snapshot';
import { SessionSignals, sessionStation } from './session-signal-viewport';

export function SessionSignalValue({
  row,
  side,
}: {
  row: PPRow;
  side: SignalColumn;
}) {
  const live = useContext(SessionSignals)?.[sessionStation(row) ?? ''];
  const ticking = Boolean(
    live?.code && live.code !== 'OK' && (live.at || row.ap_signal?.at),
  );
  const now = useDisplayNow(ticking ? 1000 : 0);
  const label = sessionSignalLabel(row, side, live, now);
  return (
    <span
      className={label.unlinked ? 'st-aviso' : undefined}
      title={label.title}
    >
      {label.text}
    </span>
  );
}
