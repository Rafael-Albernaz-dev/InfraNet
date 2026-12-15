import { useCallback, useEffect, useState } from 'react';
import {
  aiDiagAPI,
  type AIBinding,
  type AIBindingInput,
  type AIBindingTest,
  type AIProviderStatus,
} from '../../platform/wails/aidiag';
import { Button } from '../../shared/ui/Button';
import { Dialog } from '../../shared/ui/Dialog';
import { AIOptions } from './ai-options-fields';
import { defaultModel } from './ai-options';

const steps = [
  'CLI encontrada',
  'Login da assinatura',
  'MCP do InfraNet',
  'Pergunta de teste',
];

function useBindingTest() {
  const [test, setTest] = useState<AIBindingTest>();
  const [starting, setStarting] = useState(false);
  const [error, setError] = useState('');
  const activeId = test?.state === 'RUNNING' ? test.id : undefined;
  useEffect(() => {
    if (!activeId) return;
    let alive = true;
    const poll = async () => {
      const result = await aiDiagAPI
        .bindingTestStatus(activeId)
        .catch(() => undefined);
      if (alive && result?.code === 'OK') setTest(result);
    };
    const timer = setInterval(() => void poll(), 1000);
    return () => {
      alive = false;
      clearInterval(timer);
    };
  }, [activeId]);
  const start = useCallback(async (input: AIBindingInput) => {
    setStarting(true);
    setError('');
    const result = await aiDiagAPI.bindingTest(input).catch(() => undefined);
    if (result?.code === 'OK') setTest(result);
    else setError('Não foi possível iniciar o teste.');
    setStarting(false);
  }, []);
  return {
    test,
    start,
    error,
    running: starting || Boolean(activeId),
    reset: () => setTest(undefined),
  };
}

export function AIBindingDialog({
  cli,
  binding,
  testNow,
  close,
  save,
}: {
  cli: AIProviderStatus;
  binding?: AIBinding;
  testNow: boolean;
  close: () => void;
  save: (id: string) => Promise<void>;
}) {
  const [value, setValue] = useState<AIBindingInput>(
    binding || {
      provider: cli.id,
      model: defaultModel(cli.id),
      effort: 'medium',
    },
  );
  const { test, start, error, running, reset } = useBindingTest();
  const [automatic, setAutomatic] = useState(testNow);
  const [saving, setSaving] = useState(false);
  useEffect(() => {
    if (!automatic) return;
    const timer = setTimeout(() => {
      setAutomatic(false);
      void start(value);
    }, 0);
    return () => clearTimeout(timer);
  }, [automatic, start, value]);

  return (
    <Dialog
      portal
      title={`${binding ? 'Alterar' : 'Vincular'} ${cli.name}`}
      close={close}
    >
      <p className="muted">
        Usa a conta que já está logada na CLI deste computador. O InfraNet não
        guarda senha nem chave da IA.
      </p>
      <p className="muted">
        Não precisa configurar nada no Claude Code ou no Codex: a cada pergunta,
        o InfraNet abre a CLI isolada já ligada ao MCP do produto, só leitura.
      </p>
      <div className="ai-binding-fields">
        <AIOptions
          value={value}
          disabled={running || saving}
          effortLabel="Esforço de raciocínio"
          onChange={(next) => {
            setValue(next);
            reset();
          }}
        />
      </div>
      <p className="muted">
        Mais esforço: resposta mais cuidadosa e mais demorada. Dá para trocar em
        cada pergunta.
      </p>
      {test && <BindingTestSteps test={test} />}
      {error && (
        <p role="alert" className="st-off">
          {error}
        </p>
      )}
      <div className="actions">
        <Button onClick={close}>Cancelar</Button>
        <BindingPrimaryAction
          test={test}
          disabled={running || saving}
          start={() => void start(value)}
          save={(id) => {
            setSaving(true);
            void save(id).finally(() => setSaving(false));
          }}
        />
      </div>
    </Dialog>
  );
}

function BindingPrimaryAction({
  test,
  disabled,
  start,
  save,
}: {
  test?: AIBindingTest;
  disabled: boolean;
  start: () => void;
  save: (id: string) => void;
}) {
  if (test?.state === 'SUCCEEDED')
    return (
      <Button kind="primary" disabled={disabled} onClick={() => save(test.id)}>
        Vincular
      </Button>
    );
  const idleLabel = test?.state === 'FAILED' ? 'Testar de novo' : 'Testar';
  return (
    <Button kind="primary" disabled={disabled} onClick={start}>
      {disabled ? 'Testando…' : idleLabel}
    </Button>
  );
}

function BindingTestSteps({ test }: { test: AIBindingTest }) {
  return (
    <>
      <ol className="ai-phases">
        {steps.map((step, index) => {
          const detail = test.details?.[index];
          if (test.state === 'FAILED' && test.step === index + 1) {
            return (
              <li key={step} className="st-off">
                ✗ {test.error}
              </li>
            );
          }
          return (
            <li key={step} className={detail ? 'st-on' : undefined}>
              {detail ? `✓ ${detail}` : step}
              {test.state === 'RUNNING' &&
                test.step === index + 1 &&
                !detail &&
                '…'}
            </li>
          );
        })}
      </ol>
      {test.state === 'SUCCEEDED' && (
        <p className="st-on">
          Teste ok em {(test.elapsed_ms / 1000).toLocaleString('pt-BR')} s: “
          {test.answer}”.
        </p>
      )}
    </>
  );
}
