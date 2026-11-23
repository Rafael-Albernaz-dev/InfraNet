import type { PPRow } from '../../platform/wails/presentation';
import { appliedSpeed, planDiffers, sessionPlan } from './pppoe-plan';

/** Renders a session plan name with applied speed and divergence note. */
export function SessionPlanSummary({
  row,
  fastTrack,
}: {
  row: PPRow;
  fastTrack?: number;
}) {
  return (
    <>
      {sessionPlan(row.context)}
      <small
        className={`cell-sub${planDiffers(row.context) ? ' diverge' : ''}`}
      >
        {appliedSpeed(row.context)}
        {planDiffers(row.context) && ' · diferente do plano'}
        {fastTrack !== undefined &&
          fastTrack > 0 &&
          ' · limite lido, não garantido'}
      </small>
    </>
  );
}
