import type {
  EventCounts,
  EventRow,
  EventSeverity,
} from '../../platform/wails/events';
import { Button } from '../../shared/ui/Button';
import { eventDurationText } from './events-format';
import type { useEventPriority } from './event-priority-state';

const LABELS = { critical: 'Crítico', medium: 'Médio', low: 'Baixo' } as const;
const CLASSES = {
  critical: 'st-off',
  medium: 'st-aviso',
  low: 'muted',
} as const;

export function EventPriorityLabel({ severity }: { severity?: EventSeverity }) {
  return severity ? (
    <span className={CLASSES[severity]}>{LABELS[severity]}</span>
  ) : (
    '—'
  );
}

export function EventPriorityFilters(
  p: ReturnType<typeof useEventPriority> & { counts?: EventCounts },
) {
  const levels = Object.keys(LABELS) as EventSeverity[];
  return (
    <div className="chips" aria-label="Prioridade dos eventos" role="group">
      {levels.map((level) => (
        <Button
          key={level}
          className={p.levels.includes(level) ? 'on' : undefined}
          aria-pressed={p.levels.includes(level)}
          onClick={() => p.toggle(level)}
        >
          {LABELS[level]}
          {p.counts && ` · ${p.counts[level]}`}
        </Button>
      ))}
      <Button
        className={p.openOnly ? 'event-open-filter on' : 'event-open-filter'}
        aria-pressed={p.openOnly}
        onClick={() => p.setOpenOnly(!p.openOnly)}
      >
        Só em curso{p.counts && ` · ${p.counts.open}`}
      </Button>
    </div>
  );
}

export function EventDurationCell({ row }: { row: EventRow }) {
  const duration = eventDurationText(row);
  if (duration === 'em curso')
    return <span className="st-aviso">{duration}</span>;
  if (duration === '—') return <abbr title="Evento sem duração">—</abbr>;
  return duration;
}
