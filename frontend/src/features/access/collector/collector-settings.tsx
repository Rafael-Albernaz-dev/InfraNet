import { useState } from 'react';
import { collectorAPI } from '../../../platform/wails/collector';
import { Button } from '../../../shared/ui/Button';
import { Field } from '../../../shared/ui/Field';
import { KeyValues } from '../../../shared/ui/KeyValues';
import { Dialog } from '../../../shared/ui/Dialog';
import {
  collectorClock,
  collectorDate,
  useCollector,
} from './collector-context';
import { CollectorUsers } from './collector-users';

export function CollectorSettings() {
  const { status, technician } = useCollector();
  return (
    <>
      <CollectorCard key={status.host} />
      {status.selected && !technician && <CollectorUsers />}
    </>
  );
}

function CollectorCard() {
  const { status, update } = useCollector();
  const [remote, setRemote] = useState(Boolean(status.host));
  const [host, setHost] = useState(status.host);
  const [migrate, setMigrate] = useState(false);
  const [busy, setBusy] = useState(false);
  const [feedback, setFeedback] = useState('');
  const execute = async (operation: 'save' | 'test' | 'migrate') => {
    setBusy(true);
    setFeedback('');
    try {
      const result = await runCollectorOperation(operation, host, remote);
      if (result.code !== 'OK') {
        setFeedback(
          'Não foi possível conectar ao coletor. Confira o servidor e a VPN.',
        );
        return;
      }
      if (operation === 'test') setFeedback('Conectado ao coletor.');
      else update(result);
      setMigrate(false);
    } catch {
      setFeedback('Não foi possível completar a operação.');
    } finally {
      setBusy(false);
    }
  };
  return (
    <section className="card collector-settings" aria-label="Coletor">
      <h2>Coletor</h2>
      <p className="muted">
        Quem lê os equipamentos o tempo todo. No servidor, a coleta não para
        quando este computador desliga.
      </p>
      <CollectorMode remote={remote} setRemote={setRemote} disabled={busy} />
      {remote && (
        <CollectorServer
          host={host}
          setHost={setHost}
          busy={busy}
          execute={execute}
          openMigration={() => setMigrate(true)}
        />
      )}
      {!remote && status.host && (
        <Button
          kind="primary"
          disabled={busy}
          onClick={() => void execute('save')}
        >
          Salvar
        </Button>
      )}
      {feedback && <p role="status">{feedback}</p>}
      {migrate && (
        <MigrationDialog
          busy={busy}
          close={() => setMigrate(false)}
          migrate={() => void execute('migrate')}
        />
      )}
    </section>
  );
}

function CollectorMode(p: {
  remote: boolean;
  setRemote: (value: boolean) => void;
  disabled: boolean;
}) {
  return (
    <fieldset className="collector-modes">
      <legend className="sr-only">Onde coletar</legend>
      <label>
        <input
          type="radio"
          name="collector-mode"
          checked={!p.remote}
          disabled={p.disabled}
          onChange={() => p.setRemote(false)}
        />
        Neste computador{' '}
        <span className="muted">
          · para quando o computador desliga ou perde a VPN
        </span>
      </label>
      <label>
        <input
          type="radio"
          name="collector-mode"
          checked={p.remote}
          disabled={p.disabled}
          onChange={() => p.setRemote(true)}
        />
        No servidor da empresa{' '}
        <span className="muted">
          · 24 h, pelo SSH que já existe, sem porta nova
        </span>
      </label>
    </fieldset>
  );
}

function CollectorServer(p: {
  host: string;
  setHost: (value: string) => void;
  busy: boolean;
  execute: (operation: 'save' | 'test') => Promise<void>;
  openMigration: () => void;
}) {
  const { status } = useCollector();
  return (
    <>
      <Field
        layout="form"
        label="Servidor (SSH)"
        value={p.host}
        onChange={(e) => p.setHost(e.target.value)}
      />
      {status.host && <CollectorDetails openMigration={p.openMigration} />}
      <div className="actions">
        <Button
          disabled={p.busy || !p.host.trim()}
          onClick={() => void p.execute('test')}
        >
          Testar conexão
        </Button>
        <Button
          kind="primary"
          disabled={p.busy || !p.host.trim()}
          onClick={() => void p.execute('save')}
        >
          Salvar
        </Button>
      </div>
      <p className="muted">
        Com o servidor ligado, este computador para de coletar e só mostra o que
        o servidor coletou. Para outro técnico entrar, o Administrador cria um
        convite em Usuários.
      </p>
    </>
  );
}

function CollectorDetails({ openMigration }: { openMigration: () => void }) {
  const { status, technician, account } = useCollector();
  return (
    <KeyValues
      rows={[
        [
          'Situação',
          status.connected ? (
            <>
              <span className="st-on">Conectado</span>
              {status.collection_age >= 0 &&
                ` · última coleta há ${status.collection_age} s`}
            </>
          ) : (
            <span className="st-off">
              Sem resposta desde {collectorClock(status.last_response)}
            </span>
          ),
        ],
        [
          'Entrou como',
          account + (technician ? ' · Técnico' : ' · Administrador'),
        ],
        [
          'Este computador',
          status.selected
            ? [status.machine_name, 'registrado no coletor com chave própria']
                .filter(Boolean)
                .join(' · ')
            : 'Aguardando migração',
        ],
        ['Versão do serviço', status.version || undefined],
        ['Equipamentos coletados', status.equipment_count],
        [
          'Cofre',
          technician
            ? 'Próprio do servidor. As senhas não passam por este computador'
            : 'Próprio do servidor. As senhas levadas deste computador continuam guardadas aqui também',
        ],
        ...migrationRow(status, technician, openMigration),
      ]}
    />
  );
}

function migrationRow(
  status: ReturnType<typeof useCollector>['status'],
  technician: boolean,
  open: () => void,
): Parameters<typeof KeyValues>[0]['rows'] {
  if (technician) return [];
  if (status.migrated_at)
    return [
      [
        'Dados deste computador',
        [
          `Levados em ${collectorDate(status.migrated_at)}`,
          'empresas, equipamentos, credenciais e histórico',
          'cópia mantida neste computador',
        ].join(' · '),
      ],
    ];
  if (!status.migration_open) return [];
  return [
    [
      'Dados deste computador',
      <>
        Ainda não levados{' '}
        <Button onClick={open}>Levar dados deste computador</Button>
      </>,
    ],
  ];
}

function MigrationDialog(p: {
  busy: boolean;
  close: () => void;
  migrate: () => void;
}) {
  const close = () => {
    if (!p.busy) p.close();
  };
  return (
    <Dialog
      title="Levar dados deste computador para o coletor"
      close={close}
      wide
      portal
      showClose={false}
    >
      <p>Vai para o coletor tudo o que está neste computador:</p>
      <ul>
        <li>Empresas, equipamentos, grupos e observações</li>
        <li>Histórico: eventos, quedas, séries, log e configurações salvas</li>
        <li>Credenciais, cifradas pelo túnel SSH</li>
        <li>
          Sua conta, que vira a do Administrador (mesma senha e mesmo código)
        </li>
      </ul>
      <p className="muted">
        Antes, o coletor e este computador fazem backup. Nada é apagado aqui: as
        senhas continuam neste computador. Depois disso, este computador para de
        coletar. A opção só aparece enquanto o coletor está vazio.
      </p>
      <div className="dialog-actions">
        <Button disabled={p.busy} onClick={close}>
          Cancelar
        </Button>
        <Button kind="primary" disabled={p.busy} onClick={p.migrate}>
          {p.busy ? 'Levando dados…' : 'Levar dados'}
        </Button>
      </div>
    </Dialog>
  );
}

function runCollectorOperation(
  operation: 'save' | 'test' | 'migrate',
  host: string,
  remote: boolean,
) {
  if (operation === 'test') return collectorAPI.test(host);
  if (operation === 'migrate') return collectorAPI.migrate();
  return collectorAPI.configure(host, remote);
}
