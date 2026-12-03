import { useState, type FormEvent } from 'react';
import {
  collectorAPI,
  type CollectorAction,
  type CollectorMachine,
  type CollectorRole,
} from '../../../platform/wails/collector';
import { Button } from '../../../shared/ui/Button';
import { Dialog } from '../../../shared/ui/Dialog';
import { Field } from '../../../shared/ui/Field';
import { KeyValues } from '../../../shared/ui/KeyValues';
import { useCollector } from './collector-context';

export type UserDialog =
  | { mode: 'invite' }
  | { mode: 'user'; action: CollectorAction; user: string }
  | { mode: 'machine'; machine: CollectorMachine };

const userActionCopy: Record<CollectorAction, [string, string]> = {
  'invite-renew': ['Novo código', 'Novo código'],
  'invite-cancel': ['Cancelar convite', 'Cancelar convite'],
  'user-disable': ['Desligar', 'Desligar'],
  'user-enable': ['Religar', 'Religar'],
  'user-reset': ['Redefinir a senha de', 'Gerar senha provisória'],
};

export function CollectorUserDialog(p: {
  dialog: UserDialog;
  close: () => void;
  updated: () => Promise<void>;
}) {
  const [name, setName] = useState('');
  const [role, setRole] = useState<CollectorRole>('technician');
  const [receipt, setReceipt] = useState<{
    invite?: string;
    provisional?: string;
    verification?: string;
  }>();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const close = () => {
    if (!busy) p.close();
  };
  const submit = async (e: FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setError('');
    try {
      const r = await submitChange(p.dialog, name, role);
      if (r.code !== 'OK') {
        setError('Não foi possível salvar a alteração.');
        return;
      }
      await p.updated();
      if (r.data?.invite || r.data?.provisional)
        setReceipt({ ...r.data, verification: r.verification_code });
      else p.close();
    } catch {
      setError('Não foi possível salvar a alteração.');
    } finally {
      setBusy(false);
    }
  };
  if (receipt)
    return (
      <UserReceipt
        receipt={receipt}
        user={p.dialog.mode === 'user' ? p.dialog.user : name}
        close={close}
      />
    );
  const [title, action] = dialogCopy(p.dialog);
  return (
    <Dialog title={title} close={close} portal>
      <form onSubmit={(e) => void submit(e)}>
        {p.dialog.mode === 'invite' ? (
          <InviteFields
            name={name}
            setName={setName}
            role={role}
            setRole={setRole}
          />
        ) : (
          <p>{dialogExplanation(p.dialog)}</p>
        )}
        {error && <p role="alert">{error}</p>}
        <div className="dialog-actions">
          <Button onClick={close} disabled={busy}>
            Cancelar
          </Button>
          <Button type="submit" kind="primary" disabled={busy}>
            {action}
          </Button>
        </div>
      </form>
    </Dialog>
  );
}

function dialogCopy(dialog: UserDialog): [string, string] {
  if (dialog.mode === 'invite') return ['Convidar usuário', 'Gerar convite'];
  if (dialog.mode === 'machine')
    return [`Desligar ${dialog.machine.Name}?`, 'Desligar'];
  const [title, action] = userActionCopy[dialog.action];
  return [`${title} ${dialog.user}?`, action];
}

function dialogExplanation(dialog: Exclude<UserDialog, { mode: 'invite' }>) {
  if (dialog.mode === 'machine')
    return 'A chave deste computador é apagada. Para conectar novamente, ele precisa de um convite novo.';
  return {
    'invite-renew':
      'O novo código de uso único substitui o anterior e vale por 24 h.',
    'invite-cancel': 'O código atual deixa de funcionar.',
    'user-disable':
      'O usuário e os computadores dele perdem o acesso ao coletor. O histórico de Eventos permanece.',
    'user-enable':
      'O usuário volta a entrar pelo app nos computadores registrados.',
    'user-reset':
      'A senha provisória aparece uma vez. O usuário cria uma senha nova no próximo acesso e as sessões abertas são encerradas.',
  }[dialog.action];
}

function submitChange(dialog: UserDialog, name: string, role: CollectorRole) {
  if (dialog.mode === 'invite') return collectorAPI.invite(name.trim(), role);
  if (dialog.mode === 'machine')
    return collectorAPI.revokeMachine(dialog.machine.ID);
  return collectorAPI.changeUser(dialog.action, dialog.user);
}

function InviteFields(p: {
  name: string;
  setName: (value: string) => void;
  role: CollectorRole;
  setRole: (value: CollectorRole) => void;
}) {
  return (
    <>
      <Field
        label="Nome de usuário"
        layout="form"
        required
        maxLength={80}
        value={p.name}
        onChange={(e) => p.setName(e.target.value)}
      />
      <label className="form-field">
        <span>Papel</span>
        <select
          value={p.role}
          onChange={(e) =>
            p.setRole(e.target.value === 'admin' ? 'admin' : 'technician')
          }
        >
          <option value="technician">Técnico</option>
          <option value="admin">Administrador</option>
        </select>
      </label>
      <p className="muted">
        Gera um código de uso único, válido por 24 h. A pessoa precisa do app
        instalado e da VPN da empresa.
      </p>
    </>
  );
}

function UserReceipt(p: {
  receipt: { invite?: string; provisional?: string; verification?: string };
  user: string;
  close: () => void;
}) {
  const { status } = useCollector();
  const value = p.receipt.invite || p.receipt.provisional || '';
  const [copied, setCopied] = useState('');
  const close = () => {
    if (p.receipt.invite) void collectorAPI.clearInvite?.();
    p.close();
  };
  const save = async () => {
    try {
      const result = await collectorAPI.saveInvite();
      if (result !== 'CANCELLED')
        setCopied(
          result === 'OK'
            ? 'Convite salvo.'
            : 'Não foi possível salvar o convite.',
        );
    } catch {
      setCopied('Não foi possível salvar o convite.');
    }
  };
  const copy = async () => {
    try {
      await navigator.clipboard.writeText(value);
      setCopied('Copiado.');
    } catch {
      setCopied('Selecione o código para copiar.');
    }
  };
  return (
    <Dialog
      title={
        p.receipt.invite
          ? `Convite de ${p.user}`
          : `Senha provisória de ${p.user}`
      }
      close={close}
      portal
      showClose={false}
    >
      <p className="muted">
        {p.receipt.invite
          ? 'Aparece só agora. Vale por 24 h e para um computador só.'
          : 'Aparece só agora. Vale para um acesso.'}
      </p>
      <p className="codigo collector-code">{value}</p>
      <Button onClick={() => void copy()}>
        {p.receipt.invite ? 'Copiar texto' : 'Copiar código'}
      </Button>
      {p.receipt.invite && (
        <>
          {' '}
          <Button onClick={() => void save()}>Salvar arquivo de convite</Button>
        </>
      )}
      {copied && <p role="status">{copied}</p>}
      {p.receipt.invite && (
        <>
          <KeyValues
            rows={[
              ['Empresa', status.company_name],
              ['Servidor', status.host],
              ['Usuário', p.user],
            ]}
          />
          <p className="muted">
            {p.receipt.verification
              ? `Passe o código ${p.receipt.verification} por outro canal para quem receber o convite.`
              : 'No app, abra Entrar com convite, leia o arquivo ou cole o texto e crie sua senha.'}
          </p>
        </>
      )}
      <div className="dialog-actions">
        <Button kind="primary" onClick={close}>
          Pronto
        </Button>
      </div>
    </Dialog>
  );
}
