import { useState } from 'react';
import type {
  AIAskJob,
  AIBindingInput,
  AIHistoryItem,
  AIProviderStatus,
  AIStatusResult,
} from '../../platform/wails/aidiag';
import { Button } from '../../shared/ui/Button';
import { DataBlock, type DataState } from '../../shared/ui/DataBlock';
import { PageHeader } from '../../shared/ui/PageHeader';
import { Select } from '../../shared/ui/Select';
import { WorkspaceTitle } from '../../shared/ui/WorkspaceTitle';
import { AIDiagAnswer } from './ai-diag-answer';
import { AIDiagHistory } from './ai-diag-history';
import { AIDiagProgress } from './ai-diag-progress';
import { AIOptions } from './ai-options-fields';
import {
  AI_SUGGESTIONS,
  defaultQuestionForScope,
  historyItemToJob,
  scopeDisplayLabel,
} from './ai-diag-state';
import { useAIDiag } from './use-ai-diag';
import './ai-diag.css';

export type AIDiagPageProps = {
  profile: string;
  activation: string;
  scope?: string;
  onClearScope: () => void;
  onOpenEvents: () => void;
  onConfigure: () => void;
};

type FormProps = {
  clis: AIProviderStatus[];
  selection: AIBindingInput;
  select: (provider: string) => void;
  customize: (binding: AIBindingInput) => void;
  scope: string;
  onClearScope: () => void;
  question: string;
  onQuestion: (v: string) => void;
  running: boolean;
  onAsk: () => void;
  onCancel: () => void;
};

function QuestionForm(p: FormProps) {
  return (
    <>
      <div className="actions ai-options-row">
        <label>
          IA{' '}
          <Select
            value={p.selection.provider}
            disabled={p.running}
            onChange={(event) => p.select(event.target.value)}
          >
            {p.clis.map((cli) => (
              <option key={cli.id} value={cli.id}>
                {cli.name}
              </option>
            ))}
          </Select>
        </label>
        <AIOptions
          value={p.selection}
          onChange={p.customize}
          disabled={p.running}
        />
      </div>
      <p className="ai-scope-line">
        Sobre: <b>{scopeDisplayLabel(p.scope)}</b>{' '}
        {p.scope && (
          <a
            href="#ia"
            title="Perguntar sobre toda a empresa"
            onClick={(event) => {
              event.preventDefault();
              p.onClearScope();
            }}
          >
            ✕
          </a>
        )}
      </p>
      <textarea
        className="ai-question-box"
        rows={3}
        aria-label="Pergunta"
        placeholder="Ex.: por que o login maria.souza caiu hoje?"
        value={p.question}
        onChange={(event) => p.onQuestion(event.target.value)}
        disabled={p.running}
      />
      <QuestionActions {...p} />
    </>
  );
}

function QuestionActions({
  running,
  question,
  onAsk,
  onCancel,
  onQuestion,
}: FormProps) {
  return (
    <div className="actions">
      {running ? (
        <>
          <Button disabled>Perguntando…</Button>
          <Button onClick={onCancel}>Cancelar</Button>
        </>
      ) : (
        <>
          <Button kind="primary" disabled={!question.trim()} onClick={onAsk}>
            Perguntar
          </Button>
          {AI_SUGGESTIONS.map((sug) => (
            <Button key={sug} onClick={() => onQuestion(sug)}>
              {sug}
            </Button>
          ))}
        </>
      )}
    </div>
  );
}

function NoBindingNotice({ configure }: { configure: () => void }) {
  return (
    <>
      <p>
        <span className="st-aviso">Nenhuma IA vinculada.</span> Vincule a CLI
        deste computador (Claude Code, Codex ou Gemini) para perguntar.
      </p>
      <div className="actions">
        <Button kind="primary" onClick={configure}>
          Configurar IA
        </Button>
      </div>
    </>
  );
}

export function AIDiagPage({
  profile,
  activation,
  scope = '',
  onClearScope,
  onOpenEvents,
  onConfigure,
}: AIDiagPageProps) {
  const { status, history, job, ask, cancel, refresh } = useAIDiag(
    profile,
    activation,
    scope,
  );
  const [selectedHistory, setSelectedHistory] = useState<AIHistoryItem>();
  const selection = useQuestionSelection(status, scope, job);
  const { selected, question } = selection;
  const running = job?.state === 'RUNNING';
  const submit = () => {
    if (selected && question.trim() && !running) {
      setSelectedHistory(undefined);
      void ask(
        selected,
        scope.startsWith('evento:') ? scope : scopeDisplayLabel(scope),
        question.trim(),
      );
    }
  };
  const liveAnswer = job?.state === 'SUCCEEDED' ? job : undefined;
  const activeAnswer = selectedHistory
    ? historyItemToJob(selectedHistory)
    : liveAnswer;

  return (
    <div className="ai-diag-page">
      <WorkspaceTitle title="Perguntar à IA" />
      <PageHeader title="Perguntar à IA">
        <Button onClick={onConfigure}>Configurar IA</Button>
      </PageHeader>
      <div className="note">
        A IA só lê: ela não muda nada nos equipamentos. Ela vê nomes, IPs e
        logins reais pelo MCP do InfraNet, mas nunca senhas, chaves, secrets do
        PPPoE nem convites. Cada pergunta fica registrada com quem fez,
        inclusive as que falharam.
      </div>
      <DataBlock
        title="Pergunta"
        source={selected ? 'IA vinculada' : 'nenhuma IA vinculada'}
        age="—"
        data={questionState(selection, {
          scope,
          onClearScope,
          onConfigure,
          running,
          submit,
          cancel: () => void cancel(),
        })}
      />
      {job && <AIDiagProgress job={job} retry={submit} />}
      {activeAnswer && (
        <AIDiagAnswer
          key={activeAnswer.id}
          profile={profile}
          activation={activation}
          job={activeAnswer}
          onOpenEvents={onOpenEvents}
        />
      )}
      <AIDiagHistory
        history={history}
        retry={refresh}
        warning={job?.history_error}
        selectedId={selectedHistory?.id}
        onSelect={setSelectedHistory}
      />
    </div>
  );
}

function useQuestionSelection(
  status: AIStatusResult | undefined,
  scope: string,
  job: AIAskJob | undefined,
) {
  const [override, setOverride] = useState<AIBindingInput>();
  const [draft, setDraft] = useState(() => ({
    scope,
    text:
      job?.scope === scopeDisplayLabel(scope)
        ? job.question
        : defaultQuestionForScope(scope),
  }));
  const question =
    draft.scope === scope ? draft.text : defaultQuestionForScope(scope);
  const providers = status?.settings?.providers || {};
  const clis = status?.clis.filter((cli) => providers[cli.id]) || [];
  const fallback =
    providers[status?.settings?.default || ''] || providers[clis[0]?.id];
  const selected =
    override && providers[override.provider] ? override : fallback;
  return {
    loaded: status !== undefined,
    selected,
    question,
    clis,
    select: (id: string) => setOverride(providers[id]),
    customize: setOverride,
    onQuestion: (text: string) => setDraft({ scope, text }),
  };
}

function questionState(
  selection: ReturnType<typeof useQuestionSelection>,
  actions: {
    scope: string;
    onClearScope: () => void;
    onConfigure: () => void;
    running: boolean;
    submit: () => void;
    cancel: () => void;
  },
): DataState {
  if (!selection.loaded) return { state: 'loading' };
  if (!selection.selected)
    return {
      state: 'ready',
      content: <NoBindingNotice configure={actions.onConfigure} />,
    };
  return {
    state: 'ready',
    content: (
      <QuestionForm
        clis={selection.clis}
        selection={selection.selected}
        select={selection.select}
        customize={selection.customize}
        scope={actions.scope}
        onClearScope={actions.onClearScope}
        question={selection.question}
        onQuestion={selection.onQuestion}
        running={actions.running}
        onAsk={actions.submit}
        onCancel={actions.cancel}
      />
    ),
  };
}
