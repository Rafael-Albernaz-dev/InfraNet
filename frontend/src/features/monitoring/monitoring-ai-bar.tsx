import { useEffect, useState } from 'react';
import {
  aiDiagAPI,
  type AIAskJob,
  type AIAskStep,
  type AIBinding,
  type AIStatusResult,
} from '../../platform/wails/aidiag';
import { useLatestRef } from '../../shared/hooks/use-latest-ref';
import { Button } from '../../shared/ui/Button';
import { DataBlock } from '../../shared/ui/DataBlock';
import { setCachedAIJob } from '../../shared/ai-job-cache';
import {
  formatActiveRangeText,
  type ActiveChartRange,
} from './monitoring-series-format';

const MODEL_NAMES: Record<string, string> = {
  sonnet: 'Sonnet',
  opus: 'Opus',
  haiku: 'Haiku',
};

function formatModelLabel(model?: string): string {
  if (!model) return '';
  return MODEL_NAMES[model] || model;
}

type Props = {
  profile: string;
  activation: string;
  deviceName: string;
  activeRange: ActiveChartRange;
  onOpenAISettings?: () => void;
  onOpenAIHistory?: () => void;
};

type FollowUpTurn = {
  question: string;
  job?: AIAskJob;
};

const PHASE_LABELS: Record<AIAskStep['phase'], readonly [string, string]> = {
  prepare: ['Preparando os dados', 'Dados preparados'],
  connect: ['Conectando ao MCP', 'Conectado ao MCP'],
  tool: ['Consultando', 'Consultou'],
  write: ['Escrevendo a resposta', 'Resposta escrita'],
};

function buildDiagnosticPrompt(
  deviceName: string,
  range: ActiveChartRange,
): string {
  const periodText = formatActiveRangeText(range);
  const bounds = range.zoom
    ? ` (inicio_unix=${Math.floor(range.zoom[0])}, fim_unix=${Math.floor(range.zoom[1])})`
    : ` (janela=${range.window})`;
  return (
    `Diagnostique o equipamento ${deviceName} no período ${periodText}${bounds}. ` +
    'Analise gráficos do período, eventos, saúde e análise de log; ' +
    'responda com Resumo, Causa provável (com confiança), Também vi, ' +
    'O que conferir e O que a IA leu.'
  );
}

function resolveActiveBinding(settings?: {
  providers?: Record<string, AIBinding>;
  default?: string;
}): AIBinding | undefined {
  if (!settings?.providers) return undefined;
  const defKey = settings.default;
  if (defKey && settings.providers[defKey]) return settings.providers[defKey];
  return Object.values(settings.providers)[0];
}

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

function formatStepDetail(step: AIAskStep): string {
  const parts = [step.target, step.window];
  if (step.elapsed_ms > 0) {
    parts.push(`${(step.elapsed_ms / 1000).toLocaleString('pt-BR')} s`);
  }
  return parts.filter(Boolean).join(' · ');
}

function DiagStepsList({
  steps,
  running,
}: {
  steps: AIAskStep[];
  running: boolean;
}) {
  const activeIdx = running ? steps.findIndex((s) => !s.done) : -1;
  const showWrite = running && !steps.some((s) => s.phase === 'write');
  return (
    <ol className="ai-phases">
      {steps.map((step, idx) => {
        const base = PHASE_LABELS[step.phase][step.done ? 1 : 0];
        const label = step.tool ? `${base} ${step.tool}` : base;
        if (idx === activeIdx) {
          return (
            <li key={idx}>
              <span className="spin">{label}…</span>
            </li>
          );
        }
        const detail = step.done ? formatStepDetail(step) : '';
        return (
          <li key={idx} className={step.done ? 'st-on' : undefined}>
            {step.done ? '✓ ' : ''}
            {label}
            {detail && <span className="muted"> · {detail}</span>}
          </li>
        );
      })}
      {showWrite && <li>Escrevendo a resposta</li>}
    </ol>
  );
}

function FollowUpThread({ turns }: { turns: FollowUpTurn[] }) {
  if (!turns.length) return null;
  return (
    <div className="mon-diag-thread">
      {turns.map((turn, idx) => {
        const reply =
          turn.job?.answer ||
          (turn.job?.state === 'RUNNING'
            ? 'Respondendo…'
            : turn.job?.error || '');
        return (
          <div key={idx}>
            <p>
              <b>Você:</b> {turn.question}
            </p>
            {reply && (
              <p>
                <b>IA:</b> {reply}
              </p>
            )}
          </div>
        );
      })}
    </div>
  );
}

function AIDiagAnswerContent({
  job,
  turns,
  followUp,
  followUpRunning,
  onFollowUpChange,
  onFollowUpSubmit,
}: {
  job: AIAskJob;
  turns: FollowUpTurn[];
  followUp: string;
  followUpRunning: boolean;
  onFollowUpChange: (v: string) => void;
  onFollowUpSubmit: () => void;
}) {
  const steps = job.steps || [];
  const whatRead = job.what_read || 'somente leitura via MCP';
  return (
    <>
      {renderAnswerParagraphs(job.answer || '')}
      <p className="muted">
        O que a IA leu: {whatRead}. A IA pode errar: confira antes de agir.
      </p>
      {job.error && <p className="st-off">{job.error}</p>}
      <FollowUpThread turns={turns} />
      <div className="actions">
        <textarea
          rows={2}
          className="mon-diag-ask"
          aria-label="Continuar perguntando"
          placeholder="Continuar perguntando sobre este diagnóstico (ex.: isso já aconteceu este mês?)"
          value={followUp}
          onChange={(e) => onFollowUpChange(e.target.value)}
        />
        <Button
          kind="primary"
          disabled={followUpRunning}
          onClick={onFollowUpSubmit}
        >
          Perguntar
        </Button>
      </div>
      {steps.length > 0 && (
        <details className="mon-diag-steps">
          <summary>Andamento</summary>
          <DiagStepsList steps={steps} running={false} />
        </details>
      )}
    </>
  );
}

function AIDiagInlinePanel({
  job,
  turns,
  running,
  followUpRunning,
  rangeText,
  followUp,
  onFollowUpChange,
  onFollowUpSubmit,
  onClose,
  onOpenAIHistory,
}: {
  job: AIAskJob;
  turns: FollowUpTurn[];
  running: boolean;
  followUpRunning: boolean;
  rangeText: string;
  followUp: string;
  onFollowUpChange: (v: string) => void;
  onFollowUpSubmit: () => void;
  onClose: () => void;
  onOpenAIHistory?: () => void;
}) {
  const steps = job.steps || [];
  const source = [
    job.provider_label,
    formatModelLabel(job.model),
    rangeText,
    `${job.elapsed_sec} s`,
  ]
    .filter(Boolean)
    .join(' · ');

  return (
    <DataBlock
      title={running ? 'Diagnosticando' : 'Diagnóstico da IA'}
      source={source}
      age={running ? 'ao vivo' : 'agora'}
      data={{
        state: 'ready',
        content: (
          <>
            {running ? (
              <>
                <DiagStepsList steps={steps} running />
                {job.thought && (
                  <details open>
                    <summary>Pensamento da IA (ao vivo)</summary>
                    <div className="ai-thought">{job.thought}</div>
                  </details>
                )}
              </>
            ) : (
              <AIDiagAnswerContent
                job={job}
                turns={turns}
                followUp={followUp}
                followUpRunning={followUpRunning}
                onFollowUpChange={onFollowUpChange}
                onFollowUpSubmit={onFollowUpSubmit}
              />
            )}
            <div className="actions">
              {onOpenAIHistory && (
                <a
                  href="#historico-ia"
                  onClick={(e) => {
                    e.preventDefault();
                    onOpenAIHistory();
                  }}
                >
                  Ver no histórico da IA
                </a>
              )}
              {!running && <Button onClick={onClose}>Fechar</Button>}
            </div>
          </>
        ),
      }}
    />
  );
}

function useAIStatus(): AIStatusResult | undefined {
  const [status, setStatus] = useState<AIStatusResult>();
  useEffect(() => {
    let alive = true;
    void aiDiagAPI
      .status()
      .then((res) => {
        if (alive) setStatus(res);
      })
      .catch(() => {
        if (alive) setStatus({ code: 'UNAVAILABLE', clis: [] });
      });
    return () => {
      alive = false;
    };
  }, []);
  return status;
}

function usePollRunningJob(runningId: string, onJob: (next: AIAskJob) => void) {
  const latest = useLatestRef(onJob);
  useEffect(() => {
    if (!runningId) return;
    let alive = true;
    const timer = setInterval(() => {
      void aiDiagAPI
        .askStatus(runningId)
        .then((res) => {
          if (alive && res.code === 'OK' && res.job) latest.current(res.job);
        })
        .catch(() => undefined);
    }, 1000);
    return () => {
      alive = false;
      clearInterval(timer);
    };
  }, [runningId, latest]);
}

function useInlineAIDiag(
  profile: string,
  activation: string,
  deviceName: string,
) {
  const status = useAIStatus();
  const [job, setJob] = useState<AIAskJob>();
  const [turns, setTurns] = useState<FollowUpTurn[]>([]);
  const cacheKey = `${profile}|${activation}|${deviceName}`;

  const lastTurn = turns[turns.length - 1];
  const runningFollowUpId =
    lastTurn?.job?.state === 'RUNNING' ? lastTurn.job.id : '';
  const runningId = job?.state === 'RUNNING' ? job.id : runningFollowUpId;
  const pollingFollowUp = Boolean(
    runningFollowUpId && job?.state !== 'RUNNING',
  );

  usePollRunningJob(runningId, (next) => {
    setCachedAIJob(cacheKey, next);
    if (pollingFollowUp) {
      setTurns((prev) =>
        prev.map((t, i) => (i === prev.length - 1 ? { ...t, job: next } : t)),
      );
      return;
    }
    setJob(next);
  });

  const binding = resolveActiveBinding(status?.settings);
  const dispatch = (question: string, onOk: (next: AIAskJob) => void) => {
    if (!binding) return;
    void aiDiagAPI
      .askStart({
        profile,
        activation,
        provider: binding.provider,
        model: binding.model,
        effort: binding.effort,
        scope: deviceName,
        question,
      })
      .then((res) => {
        if (res.code === 'OK' && res.job) {
          setCachedAIJob(cacheKey, res.job);
          onOk(res.job);
        }
      })
      .catch(() => undefined);
  };
  const startAsk = (question: string) => {
    setTurns([]);
    dispatch(question, setJob);
  };
  const askFollowUp = (question: string) => {
    setTurns((prev) => [...prev, { question }]);
    dispatch(question, (next) => {
      setTurns((prev) =>
        prev.map((t, i) => (i === prev.length - 1 ? { ...t, job: next } : t)),
      );
    });
  };
  const cancelAsk = () => {
    const id = runningId || job?.id;
    if (!id) return;
    void aiDiagAPI
      .askCancel(id)
      .then((res) => {
        if (res.code === 'OK' && res.job) {
          setJob(res.job);
          setCachedAIJob(cacheKey, res.job);
        }
      })
      .catch(() => undefined);
  };
  return {
    binding,
    job,
    turns,
    followUpRunning: Boolean(runningFollowUpId),
    startAsk,
    askFollowUp,
    cancelAsk,
  };
}

export function MonitoringAIBar({
  profile,
  activation,
  deviceName,
  activeRange,
  onOpenAISettings,
  onOpenAIHistory,
}: Props) {
  const {
    binding,
    job,
    turns,
    followUpRunning,
    startAsk,
    askFollowUp,
    cancelAsk,
  } = useInlineAIDiag(profile, activation, deviceName);
  const [opened, setOpened] = useState(false);
  const [followUp, setFollowUp] = useState('');
  const [lastRangeText, setLastRangeText] = useState('');

  const running = opened && Boolean(binding) && job?.state === 'RUNNING';
  const rangeText = formatActiveRangeText(activeRange);

  const handleDiagnose = () => {
    setOpened(true);
    setLastRangeText(rangeText);
    startAsk(buildDiagnosticPrompt(deviceName, activeRange));
  };

  const handleFollowUp = () => {
    const q = followUp.trim();
    if (!q) return;
    setFollowUp('');
    askFollowUp(q);
  };

  const handleOpenHistory = onOpenAIHistory
    ? () => {
        const latest = turns[turns.length - 1]?.job ?? job;
        if (latest) setCachedAIJob(`${profile}|${activation}`, latest);
        onOpenAIHistory();
      }
    : undefined;

  return (
    <div className="mon-diag-bar">
      <div className="bar">
        <span className="muted">
          A IA vai olhar: <b>{running ? lastRangeText : rangeText}</b> · arraste
          no gráfico para escolher um trecho
        </span>
        <span className="grow" />
        {running ? (
          <>
            <Button disabled>Diagnosticando…</Button>
            <Button onClick={cancelAsk}>Cancelar</Button>
          </>
        ) : (
          <Button kind="primary" onClick={handleDiagnose}>
            ✦ Diagnosticar este equipamento
          </Button>
        )}
      </div>
      {opened && !binding && (
        <div className="note">
          <span className="st-aviso">Nenhuma IA vinculada.</span> Vincule a CLI
          deste computador em Configurações › IA para diagnosticar.{' '}
          {onOpenAISettings && (
            <Button onClick={onOpenAISettings}>Configurar IA</Button>
          )}
        </div>
      )}
      {opened && binding && job && (
        <AIDiagInlinePanel
          job={job}
          turns={turns}
          running={running}
          followUpRunning={followUpRunning}
          rangeText={lastRangeText || rangeText}
          followUp={followUp}
          onFollowUpChange={setFollowUp}
          onFollowUpSubmit={handleFollowUp}
          onClose={() => setOpened(false)}
          onOpenAIHistory={handleOpenHistory}
        />
      )}
    </div>
  );
}
