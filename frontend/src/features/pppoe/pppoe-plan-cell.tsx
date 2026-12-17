import type { PPRow } from '../../platform/wails/presentation';
import { appliedSpeed, planDiffers, registrationPlan } from './pppoe-plan';

export function SessionPlanSummary({
  row,
  fastTrack,
}: {
  row: PPRow;
  fastTrack?: number;
}) {
  const plan = registrationPlan(row);
  if (
    (row.catalog_missing || row.catalog_ambiguous) &&
    !row.context?.download_limit
  )
    return <span className="registration-reason">{plan}</span>;
  const speed = appliedSpeed(row.context).replace(' / ', '/');
  const differs = planDiffers(row.context);
  const hint = fastTrack ? ' · limite lido, sujeito a FastTrack' : '';
  return (
    <span
      className={
        row.catalog_missing || row.catalog_ambiguous
          ? 'registration-reason'
          : 'cell-nowrap'
      }
      title={`${plan} · ${speed}${hint}`}
    >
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
