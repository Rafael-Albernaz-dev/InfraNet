import type { PPPEntry } from '../../platform/wails/ppp-catalog';
import { SessionRate } from './session-rate-cell';
import { SessionPlanSummary } from './pppoe-plan-cell';
import { PPPStateCell } from './ppp-wallet-ui';

function isAlertDrop(
  entry: PPPEntry,
  policy: { threshold: number; minimum: number },
) {
  return (
    entry.drop !== undefined &&
    entry.peak !== undefined &&
    entry.drop >= policy.threshold &&
    entry.peak >= policy.minimum
  );
}
export function pppSpecialCell(
  entry: PPPEntry,
  column: string,
  value: string | number,
  policy: { threshold: number; minimum: number },
) {
  if (entry.session && (column === 'download' || column === 'upload'))
    return (
      <SessionRate
        device={entry.device_id}
        row={entry.session}
        direction={column}
      />
    );
  if (column === 'profile' && entry.kind === 'session' && entry.session)
    return <SessionPlanSummary row={entry.session} />;
  if (column === 'drop' && isAlertDrop(entry, policy))
    return <span className="st-off">{value}</span>;
  if (column !== 'state') return undefined;
  return entry.kind === 'server' ? (
    <span className={pppStateClass(value)}>{value}</span>
  ) : (
    <PPPStateCell entry={entry} value={value} />
  );
}

function pppStateClass(value: string | number) {
  if (value === 'OFFLINE' || value === 'Inválido') return 'st-off';
  if (value === 'ONLINE' || value === 'Válido') return 'st-on';
  return undefined;
}
