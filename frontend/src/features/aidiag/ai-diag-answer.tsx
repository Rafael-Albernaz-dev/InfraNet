import type { AIAskJob } from '../../platform/wails/aidiag';
import { Button } from '../../shared/ui/Button';
import { DataBlock, type DataState } from '../../shared/ui/DataBlock';

type Props = {
  job: AIAskJob;
  onCancel: () => void;
  onRetry: () => void;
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

function buildAnswerState(props: Props): DataState {
  const { job, onRetry, onOpenEvents } = props;
  if (job.state === 'RUNNING') {
    return { state: 'loading' };
  }
  if (job.state === 'CANCELLED') {
    return {
      state: 'empty',
      message: 'Consulta cancelada pelo usuário.',
    };
  }
  if (job.state === 'FAILED') {
    return {
      state: 'failed',
      reason: job.error || 'A consulta à IA falhou.',
      technical: `provider=${job.provider} elapsed=${job.elapsed_sec}s`,
      retry: onRetry,
    };
  }
  const cited = job.cited_events || [];
  const whatRead = job.what_read || 'somente leitura via MCP';
  return {
    state: 'ready',
    content: (
      <div className="ai-answer-body">
        {renderAnswerParagraphs(job.answer || '')}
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
  const { job, onCancel } = props;
  const source =
    job.state === 'RUNNING'
      ? job.provider_label
      : `${job.provider_label} · ${job.elapsed_sec} s`;
  const age = job.completed_at || 'agora';
  return (
    <DataBlock
      title="Resposta"
      source={source}
      age={age}
      actions={
        job.state === 'RUNNING' ? (
          <Button onClick={onCancel}>Parar</Button>
        ) : undefined
      }
      data={buildAnswerState(props)}
    />
  );
}
