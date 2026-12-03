import { useState, type FormEvent, type ReactNode } from 'react';
import { Button } from '../../../shared/ui/Button';
import { Field } from '../../../shared/ui/Field';
import { KeyValues } from '../../../shared/ui/KeyValues';
import { collectorAPI } from '../../../platform/wails/collector';
import {
  beginCollectorInstall,
  createLocalCompany,
  finishRecovery,
  prepareCollectorServer,
  type InstallState,
} from './collector-install-state';
import { RecoveryCode } from '../../../shared/ui/RecoveryCode';
import { RecoveryActions } from '../recovery-actions';

type FormProps = { state: InstallState; close: () => void };

function InstallForm(p: {
  back: () => void;
  backLabel?: string;
  submit: () => void;
  label: string;
  busy: boolean;
  children: ReactNode;
}) {
  return (
    <form
      onSubmit={(e) => {
        e.preventDefault();
        p.submit();
      }}
    >
      {p.children}
      <div className="actions">
        <Button disabled={p.busy} onClick={p.back}>
          {p.backLabel || 'Voltar'}
        </Button>
        <Button disabled={p.busy} type="submit" kind="primary">
          {p.busy ? 'Aguarde…' : p.label}
        </Button>
      </div>
    </form>
  );
}

export function AdminFields({ state: s, close }: FormProps) {
  const [confirm, setConfirm] = useState('');
  const [mismatch, setMismatch] = useState(false);
  const next = () => {
    setMismatch(confirm !== s.data.AdminPassword);
    if (confirm === s.data.AdminPassword) s.setStep('company');
  };
  return (
    <InstallForm
      back={close}
      backLabel="Voltar ao login"
      submit={next}
      label="Continuar"
      busy={s.status.busy}
    >
      <p>
        Esta é a conta de <b>Administrador</b>. Use-a para entrar e convidar a
        equipe.
      </p>
      <Field
        label="Usuário"
        autoComplete="username"
        required
        maxLength={80}
        value={s.data.Admin}
        onChange={(e) => s.patch({ Admin: e.target.value })}
      />
      <Field
        label="Senha"
        type="password"
        autoComplete="new-password"
        required
        minLength={8}
        value={s.data.AdminPassword}
        onChange={(e) => s.patch({ AdminPassword: e.target.value })}
      />
      <Field
        label="Confirmar senha"
        type="password"
        autoComplete="new-password"
        required
        value={confirm}
        onChange={(e) => setConfirm(e.target.value)}
      />
      <p className="muted">
        A conta é criada no fim, quando o coletor estiver instalado. Mínimo de 8
        caracteres.
      </p>
      {mismatch && <p role="alert">As senhas não conferem.</p>}
    </InstallForm>
  );
}

export function CompanyFields({ state: s, close }: FormProps) {
  const back = () => {
    if (s.mode === 'admin') s.setStep('account');
    else close();
  };
  const next = () => {
    if (!s.local) {
      s.setStep('server');
      return;
    }
    void s.run(() => createLocalCompany(s));
  };
  return (
    <InstallForm
      back={back}
      backLabel={s.mode === 'admin' ? 'Voltar' : 'Cancelar'}
      submit={next}
      label={s.local ? 'Criar e entrar' : 'Continuar'}
      busy={s.status.busy}
    >
      <Field
        label="Nome da empresa"
        required
        maxLength={80}
        value={s.data.Company}
        onChange={(e) => s.patch({ Company: e.target.value })}
      />
      <fieldset className="collector-modes">
        <legend>Onde coletar</legend>
        <label>
          <input
            type="radio"
            checked={!s.local}
            onChange={() => s.setLocal(false)}
          />{' '}
          Num servidor da empresa{' '}
          <span className="muted">· 24 h, para a equipe toda</span>
        </label>
        <label>
          <input
            type="radio"
            checked={s.local}
            onChange={() => s.setLocal(true)}
          />{' '}
          Neste computador{' '}
          <span className="muted">
            · só enquanto este computador estiver ligado
          </span>
        </label>
      </fieldset>
    </InstallForm>
  );
}

export function ServerFields({ state: s, close }: FormProps) {
  const back = () => {
    if (s.mode === 'update' || s.mode === 'migrate') close();
    else s.setStep('company');
  };
  return (
    <InstallForm
      back={back}
      submit={() => void s.run(() => prepareCollectorServer(s))}
      label="Conectar"
      busy={s.status.busy}
    >
      <Field
        label="Servidor"
        required
        readOnly={s.mode === 'update'}
        value={s.data.Host}
        onChange={(e) => s.patch({ Host: e.target.value })}
      />
      <Field
        label="Porta SSH"
        type="number"
        required
        min={1}
        max={65535}
        value={s.data.Port || ''}
        onChange={(e) => s.patch({ Port: Number(e.target.value) })}
      />
      <Field
        label="Usuário do servidor"
        required
        value={s.data.ServerUser}
        onChange={(e) => s.patch({ ServerUser: e.target.value })}
      />
      <fieldset className="collector-modes">
        <legend>Entrar com</legend>
        <label>
          <input
            type="radio"
            checked={!s.data.UseAgent}
            onChange={() => s.patch({ UseAgent: false })}
          />{' '}
          Senha <span className="muted">· usada também para o sudo</span>
        </label>
        <label>
          <input
            type="radio"
            checked={s.data.UseAgent}
            onChange={() => s.patch({ UseAgent: true, ServerPassword: '' })}
          />{' '}
          Chave SSH deste computador
        </label>
      </fieldset>
      <Field
        label={
          s.data.UseAgent ? 'Senha do sudo, se exigida' : 'Senha do servidor'
        }
        autoComplete="off"
        type="password"
        required={!s.data.UseAgent}
        value={s.data.ServerPassword}
        onChange={(e) => s.patch({ ServerPassword: e.target.value })}
      />
      <p className="muted">
        A senha fica só na memória até a instalação terminar. A VPN da empresa
        precisa estar ligada.
      </p>
    </InstallForm>
  );
}

export function IdentityFields({ state: s }: { state: InstallState }) {
  const existing =
    s.identity?.Registered && s.mode !== 'update' && s.mode !== 'migrate';
  const createAdmin = s.mode === 'company' && !existing;
  const next = () => {
    if (existing) {
      s.patch({ ServerPassword: '' });
      s.setStep('existing');
      return;
    }
    if (createAdmin) {
      s.setStep('collector-admin');
      return;
    }
    void s.run(() => beginCollectorInstall(s));
  };
  return (
    <InstallForm
      back={() => s.setStep('server')}
      submit={next}
      label={identityAction(existing, createAdmin)}
      busy={s.status.busy}
    >
      <p>
        {existing
          ? 'Já existe um coletor InfraNet neste servidor.'
          : 'Confira a identidade com quem administra o servidor.'}
        {!existing && s.identity?.ConsoleCommand && (
          <>
            {' '}
            No console, execute <code>{s.identity.ConsoleCommand}</code> e
            compare a impressão digital.
          </>
        )}
      </p>
      <KeyValues
        rows={[
          ['Servidor', `${s.data.Host}:${s.data.Port}`],
          ['Identidade', s.data.Fingerprint],
          s.identity?.VerificationCode
            ? ['Código de verificação', s.identity.VerificationCode]
            : ['Tipo', s.identity?.KeyType],
        ]}
      />
    </InstallForm>
  );
}

function identityAction(existing: boolean | undefined, createAdmin: boolean) {
  if (existing) return 'Usar este coletor';
  return createAdmin ? 'Confirmar identidade' : 'Confirmar e instalar';
}

export function CollectorAdminFields({ state: s }: { state: InstallState }) {
  return (
    <InstallForm
      back={() => s.setStep('identity')}
      submit={() => void s.run(() => beginCollectorInstall(s))}
      label="Instalar coletor"
      busy={s.status.busy}
    >
      <p>Crie a primeira conta de Administrador deste coletor.</p>
      <InstallAdminLogin state={s} create />
    </InstallForm>
  );
}

function InstallAdminLogin({
  state: s,
  create = false,
}: {
  state: InstallState;
  create?: boolean;
}) {
  return (
    <>
      <Field
        label={create ? 'Usuário do administrador' : 'Usuário'}
        autoComplete="username"
        required
        value={s.data.Admin}
        onChange={(e) => s.patch({ Admin: e.target.value })}
      />
      <Field
        label={create ? 'Senha do administrador' : 'Senha'}
        type="password"
        autoComplete={create ? 'new-password' : 'current-password'}
        minLength={create ? 8 : undefined}
        required
        value={s.data.AdminPassword}
        onChange={(e) => s.patch({ AdminPassword: e.target.value })}
      />
    </>
  );
}

export function ExistingCollectorFields({ state: s }: { state: InstallState }) {
  const submit = () =>
    void s.run(async () => {
      const { Host, Port, Fingerprint, Admin, AdminPassword, Company } = s.data;
      const result = await collectorAPI.useExisting({
        Host,
        Port,
        Fingerprint,
        Admin,
        AdminPassword,
        Company,
      });
      if (result.code === 'OK') s.accept(result);
      else s.error(result.code);
    });
  return (
    <InstallForm
      back={() => s.setStep('identity')}
      submit={submit}
      label="Entrar e criar a empresa"
      busy={s.status.busy}
    >
      <p>
        Entre com sua conta de Administrador neste coletor para incluir{' '}
        {s.data.Company}.
      </p>
      <InstallAdminLogin state={s} />
    </InstallForm>
  );
}

export function InstallRecovery({ state: s }: { state: InstallState }) {
  const submit = (event: FormEvent) => {
    event.preventDefault();
    void s.run(() => finishRecovery(s));
  };
  return (
    <form onSubmit={submit}>
      <h2>Guarde seu código</h2>
      <RecoveryCode value={s.recovery?.recovery || ''} />
      <RecoveryActions busy={s.status.busy} />
      <Button kind="primary" type="submit" disabled={s.status.busy}>
        Guardei meu código
      </Button>
    </form>
  );
}
