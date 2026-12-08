import { useEffect, useState } from 'react';
import {
  aiDiagAPI,
  type AIAskJob,
  type AIBinding,
  type AIStatusResult,
} from '../../platform/wails/aidiag';
import { Button } from '../../shared/ui/Button';
import { DataBlock } from '../../shared/ui/DataBlock';
import {
  formatActiveRangeText,
  type ActiveChartRange,
} from './monitoring-series-format';

type Props = {
  profile: string;
  activation: string;
  deviceName: string;
  activeRange: ActiveChartRange;
  onOpenAISettings?: () => void;
  onOpenAIHistory?: () => void;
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

function AIDiagInlinePanel({
  job,
  running,
  rangeText,
  followUp,
  onFollowUpChange,
  onFollowUpSubmit,
  onClose,
  onOpenAIHistory,
}: {
  job: AIAskJob;
  running: boolean;
  rangeText: string;
  followUp: string;
  onFollowUpChange: (v: string) => void;
  onFollowUpSubmit: () => void;
  onClose: () => void;
  onOpenAIHistory?: () => void;
}) {
  const steps = job.steps || [];
  const paragraphs = (job.answer || '')
    .split(/\n{2,}/)
    .map((p) => p.trim())
    .filter(Boolean);
  return (
    <DataBlock
      title={running ? 'Diagnosticando' : 'Diagnóstico da IA'}
      source={`${job.provider_label} · ${rangeText} · ${job.elapsed_sec} s`}
      age={running ? 'ao vivo' : 'agora'}
      data={{
        state: 'ready',
        content: (
          <>
            {running ? (
              <ol className="ai-phases">
                {steps.map((s, idx) => (
                  <li key={idx} className={s.done ? 'st-on' : undefined}>
                    {s.done ? '✓ ' : ''}
                    {s.tool || s.phase}
                  </li>
                ))}
                <li>Escrevendo a resposta…</li>
              </ol>
            ) : (
              <>
                {paragraphs.map((text, idx) => (
                  <p key={idx}>{text}</p>
                ))}
                {job.error && <p className="st-off">{job.error}</p>}
                <div className="actions">
                  <textarea
                    rows={2}
                    className="mon-diag-ask"
                    aria-label="Continuar perguntando"
                    placeholder="Continuar perguntando sobre este diagnóstico (ex.: isso já aconteceu este mês?)"
                    value={followUp}
                    onChange={(e) => onFollowUpChange(e.target.value)}
                  />
                  <Button kind="primary" onClick={onFollowUpSubmit}>
                    Perguntar
                  </Button>
                </div>
              </>
            )}
            <div className="actions">
              {onOpenAIHistory && (
                <Button onClick={onOpenAIHistory}>
                  Ver no histórico da IA
                </Button>
              )}
              {!running && <Button onClick={onClose}>Fechar</Button>}
            </div>
          </>
        ),
      }}
    />
  );
}

function useInlineAIDiag(
  profile: string,
  activation: string,
  deviceName: string,
) {
  const [status, setStatus] = useState<AIStatusResult>();
  const [job, setJob] = useState<AIAskJob>();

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

  const runningId = job?.state === 'RUNNING' ? job.id : '';
  useEffect(() => {
    if (!runningId) return;
    let alive = true;
    const timer = setInterval(() => {
      void aiDiagAPI
        .askStatus(runningId)
        .then((res) => {
          if (alive && res.code === 'OK' && res.job) setJob(res.job);
        })
        .catch(() => undefined);
    }, 1000);
    return () => {
      alive = false;
      clearInterval(timer);
    };
  }, [runningId]);

  const binding = resolveActiveBinding(status?.settings);
  const startAsk = (question: string) => {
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
        if (res.code === 'OK' && res.job) setJob(res.job);
      })
      .catch(() => undefined);
  };
  const cancelAsk = () => {
    if (!job?.id) return;
    void aiDiagAPI
      .askCancel(job.id)
      .then((res) => {
        if (res.code === 'OK' && res.job) setJob(res.job);
      })
      .catch(() => undefined);
  };
  return { binding, job, startAsk, cancelAsk };
}

export function MonitoringAIBar({
  profile,
  activation,
  deviceName,
  activeRange,
  onOpenAISettings,
  onOpenAIHistory,
}: Props) {
  const { binding, job, startAsk, cancelAsk } = useInlineAIDiag(
    profile,
    activation,
    deviceName,
  );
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
    startAsk(q);
  };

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
          running={running}
          rangeText={lastRangeText || rangeText}
          followUp={followUp}
          onFollowUpChange={setFollowUp}
          onFollowUpSubmit={handleFollowUp}
          onClose={() => setOpened(false)}
          onOpenAIHistory={onOpenAIHistory}
        />
      )}
    </div>
  );
}
