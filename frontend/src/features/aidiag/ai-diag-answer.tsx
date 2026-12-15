import { useState } from 'react';
import { Button } from '../../shared/ui/Button';
import { AIMarkdown } from './ai-markdown';
import { aiDiagAPI, type AIAskJob } from '../../platform/wails/aidiag';
import { DataBlock, type DataState } from '../../shared/ui/DataBlock';
import { effortLabels, modelLabel } from './ai-options';

type Props = {
  profile: string;
  activation: string;
  job: AIAskJob;
  onOpenEvents: () => void;
};

function AnswerActions({
  profile,
  activation,
  job,
  notify,
}: Props & { notify: (message: string) => void }) {
  const [busy, setBusy] = useState(false);
  if (!job.answer) return null;
  const run = async (action: 'copy' | 'save') => {
    setBusy(true);
    notify('');
    const code = await (
      action === 'copy'
        ? aiDiagAPI.copy(profile, activation, job.id)
        : aiDiagAPI.save(profile, activation, job.id)
    ).catch(() => 'UNAVAILABLE');
    setBusy(false);
    if (code === 'EXPORT_CANCELLED') return;
    if (code === 'OK')
      notify(action === 'copy' ? 'Resposta copiada.' : 'Arquivo salvo.');
    else if (code === 'EXPORT_EXISTS')
      notify('Esse arquivo já existe. Escolha outro nome.');
    else if (code === 'EXPORT_INVALID_DESTINATION')
      notify('Escolha um arquivo com extensão .md.');
    else
      notify(
        action === 'copy'
          ? 'Não foi possível copiar a resposta.'
          : 'Não foi possível salvar a resposta.',
      );
  };
  return (
    <>
      <Button disabled={busy} onClick={() => void run('copy')}>
        Copiar
      </Button>
      <Button disabled={busy} onClick={() => void run('save')}>
        Salvar .md
      </Button>
    </>
  );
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

function buildAnswerState(props: Props, message: string): DataState {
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
          <AIMarkdown text={answerText} />
        ) : (
          <p className="muted">Resposta não guardada</p>
        )}
        {message && <p role="status">{message}</p>}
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
  const [message, setMessage] = useState('');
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
      className="ai-answer"
      actions={job.answer && <AnswerActions {...props} notify={setMessage} />}
      data={buildAnswerState(props, message)}
    />
  );
}
