import { BlockSection } from '../../../shared/ui/BlockSection';
import { useCallback, useEffect, useRef, useState } from 'react';
import {
  collectorAPI,
  type CollectorAction,
  type CollectorMachine,
  type CollectorUser,
} from '../../../platform/wails/collector';
import { Button } from '../../../shared/ui/Button';
import { DataTable } from '../../../shared/ui/DataTable';
import { collectorDate, useCollector } from './collector-context';
import { CollectorUserDialog, type UserDialog } from './collector-users-dialog';

const userReadError = 'Não foi possível consultar os usuários do coletor.';

function useCollectorUsersPolling(
  connected: boolean,
  doc: Document | undefined,
  refresh: () => Promise<void>,
) {
  useEffect(() => {
    if (!connected || !doc) return;
    let pending = false;
    const update = () => {
      if (pending || doc.hidden) return;
      pending = true;
      void refresh().finally(() => {
        pending = false;
      });
    };
    const initial = setTimeout(update, 0);
    const timer = setInterval(update, 5000);
    doc.addEventListener('visibilitychange', update);
    return () => {
      clearTimeout(initial);
      clearInterval(timer);
      doc.removeEventListener('visibilitychange', update);
    };
  }, [refresh, connected, doc]);
}

function useCollectorUsers(connected: boolean, doc: Document | undefined) {
  const [users, setUsers] = useState<CollectorUser[]>([]);
  const [machines, setMachines] = useState<CollectorMachine[]>([]);
  const [error, setError] = useState('');
  const owner = useRef(doc);
  useEffect(() => {
    owner.current = doc;
    return () => {
      owner.current = undefined;
    };
  }, [doc]);
  const refresh = useCallback(async () => {
    if (!doc || doc.hidden) return;
    const canPublish = () => owner.current === doc && !doc.hidden;
    try {
      const r = await collectorAPI.users();
      if (!canPublish()) return;
      if (r.code !== 'OK') {
        setError(userReadError);
        return;
      }
      setUsers(r.data?.users || []);
      setMachines(r.data?.machines || []);
      setError('');
    } catch {
      if (canPublish()) setError(userReadError);
    }
  }, [doc]);
  useCollectorUsersPolling(connected, doc, refresh);
  return { users, machines, error, refresh };
}

export function CollectorUsers() {
  const { status, account } = useCollector();
  const [root, setRoot] = useState<HTMLElement | null>(null);
  const { users, machines, error, refresh } = useCollectorUsers(
    status.connected,
    root?.ownerDocument,
  );
  const [dialog, setDialog] = useState<UserDialog>();
  const edit = (action: CollectorAction, user: string) =>
    setDialog({ mode: 'user', action, user });
  return (
    <BlockSection
      title="Usuários do coletor"
      className="collector-users-card"
      rootRef={setRoot}
    >
      <p className="muted">
        Cada pessoa entra com o próprio usuário e senha. Todos veem todas as
        empresas do coletor. Terminal e leituras ao vivo ficam registrados em
        Eventos com o nome de quem pediu.
      </p>
      {error && <p role="alert">{error}</p>}
      <UsersTable
        users={users}
        account={account}
        disabled={!status.connected}
        edit={edit}
        invite={() => setDialog({ mode: 'invite' })}
      />
      <h3>Computadores com acesso</h3>
      <p className="muted">
        Cada computador conecta com uma chave própria, criada quando o técnico
        usa o convite. Desligar apaga a chave no coletor.
      </p>
      <MachinesTable
        machines={machines}
        disabled={!status.connected}
        revoke={(machine) => setDialog({ mode: 'machine', machine })}
      />
      {dialog && (
        <CollectorUserDialog
          dialog={dialog}
          close={() => setDialog(undefined)}
          updated={refresh}
        />
      )}
    </BlockSection>
  );
}

function UsersTable(p: {
  users: CollectorUser[];
  account: string;
  disabled: boolean;
  edit: (action: CollectorAction, user: string) => void;
  invite: () => void;
}) {
  return (
    <div className="table-region">
      <DataTable
        aria-label="Usuários"
        extra={
          <Button kind="primary" disabled={p.disabled} onClick={p.invite}>
            Convidar usuário
          </Button>
        }
        emptyMessage={() => 'Nenhum usuário disponível'}
      >
        <thead>
          <tr>
            {[
              'Usuário',
              'Papel',
              'Computadores',
              'Último acesso',
              'Situação',
              'Ações',
            ].map((h) => (
              <th key={h} data-column={h}>
                {h}
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {p.users.map((user) => (
            <tr key={user.Name} data-row-id={user.Name}>
              <td>{user.Name}</td>
              <td>{user.Role === 'admin' ? 'Administrador' : 'Técnico'}</td>
              <td>{user.MachineCount}</td>
              <td>{collectorDate(user.LastAccess)}</td>
              <td>{userStatus(user)}</td>
              <td>
                {user.Name === p.account ? (
                  <span className="muted">você</span>
                ) : (
                  <UserActions
                    user={user}
                    disabled={p.disabled}
                    edit={p.edit}
                  />
                )}
              </td>
            </tr>
          ))}
        </tbody>
      </DataTable>
    </div>
  );
}

function userStatus(user: CollectorUser) {
  if (user.Disabled) return <span className="muted">Desligado</span>;
  if (hasInvite(user))
    return (
      <span className="st-aviso">
        Convite até {collectorDate(user.InviteUntil)}
      </span>
    );
  return <span className="st-on">Ativo</span>;
}

function hasInvite(user: CollectorUser) {
  return Boolean(user.InviteUntil && !user.InviteUntil.startsWith('0001-'));
}

function UserActions(p: {
  user: CollectorUser;
  disabled: boolean;
  edit: (action: CollectorAction, user: string) => void;
}) {
  const edit = (action: CollectorAction) => () => p.edit(action, p.user.Name);
  if (p.user.Disabled)
    return (
      <Button disabled={p.disabled} onClick={edit('user-enable')}>
        Religar
      </Button>
    );
  if (hasInvite(p.user))
    return (
      <>
        <Button disabled={p.disabled} onClick={edit('invite-renew')}>
          Novo código
        </Button>{' '}
        <Button disabled={p.disabled} onClick={edit('invite-cancel')}>
          Cancelar convite
        </Button>
      </>
    );
  return (
    <>
      {p.user.NeedsMachineInvite && (
        <Button disabled={p.disabled} onClick={edit('invite-renew')}>
          Novo código
        </Button>
      )}{' '}
      <Button disabled={p.disabled} onClick={edit('user-reset')}>
        Redefinir senha
      </Button>{' '}
      <Button disabled={p.disabled} onClick={edit('user-disable')}>
        Desligar
      </Button>
    </>
  );
}

function MachinesTable(p: {
  machines: CollectorMachine[];
  disabled: boolean;
  revoke: (m: CollectorMachine) => void;
}) {
  return (
    <div className="table-region">
      <DataTable
        aria-label="Computadores"
        emptyMessage={() => 'Nenhum computador disponível'}
      >
        <thead>
          <tr>
            {[
              'Computador',
              'Usuário',
              'Registrado em',
              'Último acesso',
              'Ações',
            ].map((h) => (
              <th key={h} data-column={h}>
                {h}
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {p.machines.map((machine) => (
            <tr key={machine.ID} data-row-id={machine.ID}>
              <td>{machine.Name}</td>
              <td>{machine.User}</td>
              <td>{collectorDate(machine.RegisteredAt)}</td>
              <td>
                {machine.UserDisabled
                  ? 'Sem acesso · usuário desligado'
                  : collectorDate(machine.LastAccess)}
              </td>
              <td>
                <MachineAction
                  machine={machine}
                  disabled={p.disabled}
                  revoke={p.revoke}
                />
              </td>
            </tr>
          ))}
        </tbody>
      </DataTable>
    </div>
  );
}

function MachineAction(p: {
  machine: CollectorMachine;
  disabled: boolean;
  revoke: (m: CollectorMachine) => void;
}) {
  if (p.machine.Current) return <span className="muted">este computador</span>;
  if (p.machine.UserDisabled) return '—';
  return (
    <Button disabled={p.disabled} onClick={() => p.revoke(p.machine)}>
      Desligar
    </Button>
  );
}
