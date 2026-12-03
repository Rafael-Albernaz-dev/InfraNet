import type { AIAskJob } from '../../platform/wails/aidiag';
import { DataBlock, type DataState } from '../../shared/ui/DataBlock';
import { effortLabels, modelLabel } from './ai-options';

type Props = {
  job: AIAskJob;
  onOpenEvents: () => void;
};

function renderAnswerParagraphs(answer: string) {
  const paragraphs = answer
    .split(/\n{2,}/)
    .map((p) => p.trim())
    .filter(Boolean);
  return paragraphs.map((text, idx) => {
    const colon = text.indexOf(':');
    if (colon > 0 && colon <= 24) {
      return (
        <p key={idx}>
          <b>{text.slice(0, colon + 1)}</b>
          {text.slice(colon + 1)}
        </p>
      );
    }
    return <p key={idx}>{text}</p>;
  });
}

function HistorySteps({ steps }: { steps: string[] }) {
  if (steps.length === 0) return null;
  return (
    <details open>
      <summary>Passos ({steps.length})</summary>
      <ol className="ai-phases">
        {steps.map((step, idx) => (
          <li key={idx}>{step}</li>
        ))}
      </ol>
    </details>
  );
}

function buildAnswerState(props: Props): DataState {
  const { job, onOpenEvents } = props;
  const cited = job.cited_events || [];
  const whatRead = job.what_read || 'somente leitura via MCP';
  const answerText = (job.answer || '').trim();
  const steps = job.history_steps || [];
  return {
    state: 'ready',
    content: (
      <div className="ai-answer-body">
        {job.from_history && (
          <p>
            <b>Pergunta:</b> {job.question}
          </p>
        )}
        {answerText ? (
          renderAnswerParagraphs(answerText)
        ) : (
          <p className="muted">Resposta não guardada</p>
        )}
        {job.from_history && <HistorySteps steps={steps} />}
        {cited.length > 0 && (
          <p>
            <b>Eventos citados:</b>{' '}
            {cited.map((ev, idx) => (
              <span key={`${ev.label}-${idx}`}>
                {idx > 0 && ' · '}
                <a
                  href="#eventos"
                  onClick={(e) => {
                    e.preventDefault();
                    onOpenEvents();
                  }}
                >
                  {ev.label}
                </a>
              </span>
            ))}
          </p>
        )}
        <p className="muted">
          O que a IA leu: {whatRead}. Nada foi alterado. A IA pode errar:
          confira os eventos antes de agir.
        </p>
      </div>
    ),
  };
}

export function AIDiagAnswer(props: Props) {
  const { job } = props;
  const elapsed =
    job.from_history && job.state === 'CANCELLED'
      ? 'cancelada'
      : `${job.elapsed_sec} s`;
  const source = [
    job.provider_label,
    modelLabel(job.provider, job.model || ''),
    job.effort && effortLabels[job.effort],
    elapsed,
  ]
    .filter(Boolean)
    .join(' · ');
  const age = job.completed_at || 'agora';
  return (
    <DataBlock
      title="Resposta"
      source={source}
      age={/^\d{2}:\d{2}$/.test(age) ? `hoje ${age}` : age}
      data={buildAnswerState(props)}
    />
  );
}
