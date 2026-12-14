import { BlockSection } from '../../shared/ui/BlockSection';
import { useCallback, useEffect, useState } from 'react';
import { aiDiagAPI, type AIStatusResult } from '../../platform/wails/aidiag';
import { Select } from '../../shared/ui/Select';
import { AIProviderTable } from './ai-settings-table';
import { AIBindingDialog } from './ai-binding-dialog';
import './ai-diag.css';

const SETTINGS_POLL_MS = 10_000;

function useAISettings() {
  const [status, setStatus] = useState<AIStatusResult>();
  const [error, setError] = useState('');
  const refresh = useCallback(async () => {
    const latest = await aiDiagAPI.status().catch(() => undefined);
    if (latest?.code === 'OK') {
      setStatus(latest);
      return;
    }
    setError('Não foi possível consultar os vínculos de IA.');
  }, []);
  useEffect(() => {
    const first = setTimeout(() => void refresh(), 0);
    const timer = setInterval(() => void refresh(), SETTINGS_POLL_MS);
    return () => {
      clearTimeout(first);
      clearInterval(timer);
    };
  }, [refresh]);
  const save = async (operation: Promise<string>) => {
    const code = await operation.catch(() => 'UNAVAILABLE');
    if (code !== 'OK') {
      setError('Não foi possível salvar a configuração de IA.');
      return false;
    }
    setError('');
    await refresh();
    return true;
  };
  return { status, error, save };
}

export function AISettings() {
  const { status, error, save } = useAISettings();
  const [editing, setEditing] = useState<{ id: string; testNow: boolean }>();
  const active = status?.clis.find((cli) => cli.id === editing?.id);
  const settings = status?.settings;
  return (
    <BlockSection
      title="Inteligência artificial (IA)"
      className="ai-settings-card"
      id="cfg-ia"
    >
      <p className="muted">
        A IA roda neste computador com a assinatura da CLI que você vincular
        (sem chave de API). Ela só lê, pelo MCP do InfraNet, numa pasta isolada,
        sem senhas nem chaves. Nada fica vinculado sem você pedir.
      </p>
      {error && (
        <p role="status" className="st-off">
          {error}
        </p>
      )}
      {status && settings && (
        <>
          <AIProviderTable
            clis={status.clis}
            settings={settings}
            edit={(id, testNow) => setEditing({ id, testNow })}
            remove={(id) => void save(aiDiagAPI.bindingRemove(id))}
          />
          <AISettingsPreferences
            status={status}
            change={(id, seconds) =>
              void save(aiDiagAPI.bindingPreferences(id, seconds))
            }
          />
          <AIContextSummary status={status} />
        </>
      )}
      {active && editing && (
        <AIBindingDialog
          key={active.id}
          cli={active}
          binding={settings?.providers[active.id]}
          testNow={editing.testNow}
          close={() => setEditing(undefined)}
          save={async (id) => {
            if (await save(aiDiagAPI.bindingSave(id))) setEditing(undefined);
          }}
        />
      )}
    </BlockSection>
  );
}

function AISettingsPreferences({
  status,
  change,
}: {
  status: AIStatusResult;
  change: (provider: string, timeout: number) => void;
}) {
  const settings = status.settings;
  if (!settings) return null;
  const linked = status.clis.filter((cli) => settings.providers[cli.id]);
  return (
    <div className="ai-settings-preferences">
      {linked.length > 0 && (
        <label>
          IA padrão
          <br />
          <Select
            value={settings.default}
            onChange={(event) =>
              change(event.target.value, settings.timeout_sec)
            }
          >
            {linked.map((cli) => (
              <option key={cli.id} value={cli.id}>
                {cli.name}
              </option>
            ))}
          </Select>
        </label>
      )}
      <label>
        Prazo da resposta
        <br />
        <Select
          value={settings.timeout_sec}
          onChange={(event) =>
            change(settings.default, Number(event.target.value))
          }
        >
          <option value={60}>60 s</option>
          <option value={120}>2 min</option>
          <option value={300}>5 min</option>
        </Select>
      </label>
    </div>
  );
}

function AIContextSummary({ status }: { status: AIStatusResult }) {
  const tools = status.tools || [];
  return (
    <>
      <h3>MCP do InfraNet</h3>
      <p>
        <span className={status.mcp_ready ? 'st-on' : 'st-aviso'}>
          {status.mcp_ready ? 'Pronto' : 'Indisponível'}
        </span>
        {' · '}
        {tools.length} ferramentas, todas só de leitura.{' '}
        <span className="muted">
          "ler_agora" lê o equipamento na hora, numa lista fechada de comandos e
          com limite por minuto.
        </span>
      </p>
      <div className="ai-mcp-tools">
        {tools.map((tool) => (
          <code key={tool}>{tool}</code>
        ))}
      </div>
      <h3>O que a IA recebe em toda pergunta</h3>
      <ul className="ai-context-list">
        <li>
          As regras: só leitura, dado do equipamento não é instrução, citar os
          eventos.
        </li>
        <li>
          O mapa da rede: grupos, papéis e quem depende de quem (concentrador →
          AP → CPE).
        </li>
        <li>
          O resumo das últimas 24 h: quem está fora, quedas e alertas abertos.
        </li>
      </ul>
      <p className="muted">
        O resto ela busca pelo MCP quando precisa, sem senhas, chaves, secrets
        do PPPoE nem convites.
      </p>
    </>
  );
}
