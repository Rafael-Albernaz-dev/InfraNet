import type {
  AIBinding,
  AIProviderStatus,
  AISettings,
} from '../../platform/wails/aidiag';
import { Button } from '../../shared/ui/Button';
import { DataTable } from '../../shared/ui/DataTable';
import { effortLabels, modelLabel } from './ai-options';

type Props = {
  clis: AIProviderStatus[];
  settings: AISettings;
  edit: (id: string, testNow: boolean) => void;
  remove: (id: string) => void;
};

function LastTest({ binding }: { binding?: AIBinding }) {
  if (!binding) return '—';
  const when = new Date(binding.tested_at).toLocaleString('pt-BR', {
    day: '2-digit',
    month: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
  });
  return `${when} · ok em ${(binding.test_ms / 1000).toLocaleString('pt-BR')} s`;
}

function ProviderActions({
  cli,
  binding,
  edit,
  remove,
}: {
  cli: AIProviderStatus;
  binding?: AIBinding;
  edit: Props['edit'];
  remove: Props['remove'];
}) {
  if (binding)
    return (
      <div className="ai-provider-actions">
        <Button onClick={() => edit(cli.id, true)}>Testar</Button>
        <Button onClick={() => edit(cli.id, false)}>Alterar</Button>
        <Button onClick={() => remove(cli.id)}>Desvincular</Button>
      </div>
    );
  if (!cli.installed && !cli.available)
    return <span className="muted">Instale e entre com a sua conta</span>;
  return (
    <Button kind="primary" onClick={() => edit(cli.id, false)}>
      Vincular
    </Button>
  );
}

function detectionClass(cli: AIProviderStatus) {
  if (cli.available) return 'st-on';
  return cli.installed ? 'st-aviso' : 'muted';
}

export function AIProviderTable({ clis, settings, edit, remove }: Props) {
  return (
    <div className="ai-provider-table">
      <DataTable plain aria-label="IAs deste computador">
        <colgroup>
          <col className="ai-col-provider" />
          <col className="ai-col-detection" />
          <col className="ai-col-status" />
          <col className="ai-col-model" />
          <col className="ai-col-tested" />
          <col />
        </colgroup>
        <thead>
          <tr>
            <th>IA</th>
            <th>Neste computador</th>
            <th>Situação</th>
            <th>Modelo · esforço</th>
            <th>Último teste</th>
            <th>Ações</th>
          </tr>
        </thead>
        <tbody>
          {clis.map((cli) => {
            const binding = settings.providers[cli.id];
            const detection = detectionClass(cli);
            return (
              <tr key={cli.id}>
                <td>{cli.name}</td>
                <td className={detection}>{cli.status}</td>
                <td className={binding ? 'st-on' : 'muted'}>
                  {binding ? 'Vinculada' : 'Não vinculada'}
                </td>
                <td>
                  {binding
                    ? `${modelLabel(cli.id, binding.model)} · ${effortLabels[binding.effort]}`
                    : '—'}
                </td>
                <td>
                  <LastTest binding={binding} />
                </td>
                <td>
                  <ProviderActions
                    cli={cli}
                    binding={binding}
                    edit={edit}
                    remove={remove}
                  />
                </td>
              </tr>
            );
          })}
        </tbody>
      </DataTable>
    </div>
  );
}
