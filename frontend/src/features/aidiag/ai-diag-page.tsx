import { useState } from 'react';
import type { AIProviderStatus } from '../../platform/wails/aidiag';
import { Button } from '../../shared/ui/Button';
import { DataBlock } from '../../shared/ui/DataBlock';
import { PageHeader } from '../../shared/ui/PageHeader';
import { Select } from '../../shared/ui/Select';
import { WorkspaceTitle } from '../../shared/ui/WorkspaceTitle';
import { AIDiagAnswer } from './ai-diag-answer';
import { AIDiagHistory } from './ai-diag-history';
import {
  AI_SUGGESTIONS,
  defaultQuestionForScope,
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
};

function firstAvailableProvider(clis: AIProviderStatus[]): string {
  const found = clis.find((c) => c.available);
  return found ? found.id : '';
}

function NoCLINotice() {
  return (
    <p>
      <span className="st-aviso">Nenhuma IA encontrada neste computador.</span>{' '}
      Instale e entre com a sua conta no Claude Code, no Codex ou no Gemini
      (agy); o InfraNet usa a assinatura que já estiver logada, sem chave de
      API.
    </p>
  );
}

function QuestionForm(p: {
  clis: AIProviderStatus[];
  provider: string;
  onProvider: (v: string) => void;
  scope: string;
  onClearScope: () => void;
  question: string;
  onQuestion: (v: string) => void;
  running: boolean;
  onAsk: () => void;
  onCancel: () => void;
}) {
  const scopeLabel = scopeDisplayLabel(p.scope);
  return (
    <>
      <label>
        IA{' '}
        <Select
          aria-label="IA"
          value={p.provider}
          onChange={(e) => p.onProvider(e.target.value)}
          disabled={p.running}
        >
          {p.clis.map((c) => (
            <option key={c.id} value={c.id} disabled={!c.available}>
              {c.name} · {c.status}
            </option>
          ))}
        </Select>
      </label>
      <p className="ai-scope-line">
        Sobre: <b>{scopeLabel}</b>
        {p.scope && (
          <>
            {' '}
            <a
              href="#ia"
              title="Perguntar sobre toda a empresa"
              onClick={(e) => {
                e.preventDefault();
                p.onClearScope();
              }}
            >
              ✕
            </a>
          </>
        )}
      </p>
      <textarea
        className="ai-question-box"
        rows={3}
        aria-label="Pergunta"
        placeholder="Ex.: por que o cliente-0007 caiu hoje?"
        value={p.question}
        onChange={(e) => p.onQuestion(e.target.value)}
        disabled={p.running}
      />
      <div className="actions">
        {p.running ? (
          <Button onClick={p.onCancel}>Parar</Button>
        ) : (
          <Button kind="primary" disabled={!p.provider} onClick={p.onAsk}>
            Perguntar
          </Button>
        )}
        {AI_SUGGESTIONS.map((sug) => (
          <Button
            key={sug}
            disabled={p.running}
            onClick={() => p.onQuestion(sug)}
          >
            {sug}
          </Button>
        ))}
      </div>
    </>
  );
}

export function AIDiagPage(props: AIDiagPageProps) {
  const { profile, activation, scope = '', onClearScope, onOpenEvents } = props;
  const { clis, statusLoaded, history, job, ask, cancel } = useAIDiag(
    profile,
    activation,
  );
  const [selectedProvider, setSelectedProvider] = useState('');
  const [draft, setDraft] = useState(() => ({
    scope,
    text: defaultQuestionForScope(scope),
  }));

  const question =
    draft.scope === scope ? draft.text : defaultQuestionForScope(scope);
  const setQuestion = (text: string) => setDraft({ scope, text });
  const availableProvider = firstAvailableProvider(clis);
  const provider = clis.some((c) => c.id === selectedProvider && c.available)
    ? selectedProvider
    : availableProvider;
  const noCLI = statusLoaded && !availableProvider;
  const running = job?.state === 'RUNNING';
  const submit = () => {
    if (!provider || !question.trim()) return;
    void ask(provider, scopeDisplayLabel(scope), question.trim());
  };

  return (
    <div className="ai-diag-page">
      <WorkspaceTitle title="Perguntar à IA" />
      <PageHeader title="Perguntar à IA" />
      <div className="note">
        A IA só lê: ela não muda nada nos equipamentos. Ela recebe códigos no
        lugar de nomes, IPs, MACs e logins (ex.: cliente-0007); a tradução fica
        só neste computador. Cada pergunta fica registrada com quem fez.
      </div>
      <DataBlock
        title="Pergunta"
        source="IA deste computador"
        age="—"
        data={{
          state: 'ready',
          content: noCLI ? (
            <NoCLINotice />
          ) : (
            <QuestionForm
              clis={clis}
              provider={provider}
              onProvider={setSelectedProvider}
              scope={scope}
              onClearScope={onClearScope}
              question={question}
              onQuestion={setQuestion}
              running={running}
              onAsk={submit}
              onCancel={() => void cancel()}
            />
          ),
        }}
      />
      {job && !noCLI && (
        <AIDiagAnswer
          job={job}
          onCancel={() => void cancel()}
          onRetry={submit}
          onOpenEvents={onOpenEvents}
        />
      )}
      <AIDiagHistory items={history} />
    </div>
  );
}
