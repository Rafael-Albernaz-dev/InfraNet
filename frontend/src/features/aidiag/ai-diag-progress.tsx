import type { AIAskJob, AIAskStep } from '../../platform/wails/aidiag';
import { Button } from '../../shared/ui/Button';
import { DataBlock } from '../../shared/ui/DataBlock';

const phases = {
  prepare: ['Preparando os dados', 'Dados preparados'],
  connect: ['Conectando ao MCP do InfraNet', 'Conectada ao MCP do InfraNet'],
  tool: ['Consultando', 'Consultou'],
  write: ['Escrevendo a resposta', 'Resposta escrita'],
} as const;

function stepText(step: AIAskStep) {
  const label = phases[step.phase][step.done ? 1 : 0];
  return step.tool ? `${label} ${step.tool}` : label;
}

function ProgressStep({
  step,
  active,
  provider,
}: {
  step: AIAskStep;
  active: boolean;
  provider: string;
}) {
  let label = stepText(step);
  if (step.phase === 'connect' && step.done) {
    label = `${provider === 'claude' ? 'Claude' : provider} conectado ao MCP do InfraNet`;
  }
  if (active)
    return (
      <li>
        <span className="spin">{label}…</span>
      </li>
    );
  const context = step.phase === 'prepare' ? 'pseudônimos e mapa da rede' : '';
  const detail = [
    context,
    step.target,
    step.window,
    `${(step.elapsed_ms / 1000).toLocaleString('pt-BR')} s`,
  ]
    .filter(Boolean)
    .join(' · ');
  return (
    <li className={step.done ? 'st-on' : undefined}>
      {step.done && '✓ '}
      {label}
      {step.done && step.phase !== 'write' && (
        <span className="muted"> · {detail}</span>
      )}
    </li>
  );
}

function ProgressTimeline({ job }: { job: AIAskJob }) {
  const steps = job.steps || [];
  if (steps.length === 0) return null;
  const active =
    job.state === 'RUNNING' ? steps.findIndex((step) => !step.done) : -1;
  const showWriting =
    job.state === 'RUNNING' && !steps.some((step) => step.phase === 'write');
  return (
    <ol className="ai-phases">
      {steps.map((step, index) => (
        <ProgressStep
          key={index}
          step={step}
          active={active === index}
          provider={job.provider === 'claude' ? 'claude' : job.provider_label}
        />
      ))}
      {showWriting && <li>Escrevendo a resposta</li>}
    </ol>
  );
}

export function AIDiagProgress({
  job,
  retry,
}: {
  job: AIAskJob;
  retry: () => void;
}) {
  return (
    <DataBlock
      title="Andamento"
      source={`${job.provider_label} · ${job.elapsed_sec} s de ${job.timeout_sec ?? 120} s`}
      age="agora"
      data={{
        state: 'ready',
        content: (
          <>
            <ProgressTimeline job={job} />
            {job.thought && (
              <details open>
                <summary>Pensamento da IA (ao vivo, em códigos)</summary>
                <div className="ai-thought">{job.thought}</div>
              </details>
            )}
            {job.state === 'FAILED' && (
              <>
                <p role="alert" className="st-off">
                  {job.error}
                </p>
                <Button kind="primary" onClick={retry}>
                  Tentar de novo
                </Button>
                <details>
                  <summary>Detalhe técnico</summary>
                  <code>
                    {job.provider} · {job.elapsed_sec} s ·{' '}
                    {job.id || 'início da consulta'}
                  </code>
                </details>
              </>
            )}
            {job.state === 'CANCELLED' && (
              <p className="muted">Consulta cancelada pelo usuário.</p>
            )}
          </>
        ),
      }}
    />
  );
}
