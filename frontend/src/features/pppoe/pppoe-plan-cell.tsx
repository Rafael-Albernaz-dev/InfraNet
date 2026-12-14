import type { PPRow } from '../../platform/wails/presentation';
import { appliedSpeed, planDiffers, sessionPlan } from './pppoe-plan';

export function SessionPlanSummary({
  row,
  fastTrack,
}: {
  row: PPRow;
  fastTrack?: number;
}) {
  const plan = sessionPlan(row.context);
  const speed = appliedSpeed(row.context).replace(' / ', '/');
  const differs = planDiffers(row.context);
  const hint = fastTrack ? ' · limite lido, sujeito a FastTrack' : '';
  return (
    <span className="cell-nowrap" title={`${plan} · ${speed}${hint}`}>
      <span>{plan}</span>{' '}
      <small className="muted">
        · <span>{speed}</span>
      </small>
      {differs && (
        <strong
          className="diverge"
          title="A velocidade aplicada difere da velocidade cadastrada no plano."
        >
          {' '}
          ≠ plano
        </strong>
      )}
    </span>
  );
}
