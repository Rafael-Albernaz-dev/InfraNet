import { useState, type FormEvent } from 'react';
import type { Company, DesktopProps } from '../features/access/desktop-model';
import { Button } from '../shared/ui/Button';
import { Dialog } from '../shared/ui/Dialog';
import { Field } from '../shared/ui/Field';

export function CompanyLogin(p: {
  company: Company;
  account: string;
  host?: string;
  showDestination?: boolean;
  busy: boolean;
  error: string;
  close: () => void;
  login: NonNullable<DesktopProps['loginCompany']>;
}) {
  const [name, setName] = useState(p.account);
  const [password, setPassword] = useState('');
  const [remember, setRemember] = useState(true);
  const submit = async (event: FormEvent) => {
    event.preventDefault();
    const entered = await p.login(p.company.id, name, password, remember);
    setPassword('');
    if (entered) p.close();
  };
  return (
    <Dialog title={`Entrar em ${p.company.name}`} close={p.close}>
      <form onSubmit={(event) => void submit(event)}>
        {p.showDestination !== false && (
          <p className="muted">
            {p.host
              ? `Coletor ${p.host} · use sua conta deste coletor.`
              : 'Conta local deste computador.'}
          </p>
        )}
        <Field
          label="Usuário"
          autoComplete="username"
          required
          value={name}
          onChange={(e) => setName(e.target.value)}
        />
        <Field
          label="Senha"
          type="password"
          autoComplete="current-password"
          required
          value={password}
          onChange={(e) => setPassword(e.target.value)}
        />
        <label className="lg-check">
          <input
            type="checkbox"
            checked={remember}
            onChange={(e) => setRemember(e.target.checked)}
          />{' '}
          Manter sessão
        </label>
        {p.error && (
          <p role="alert" className="msg-erro">
            {p.error}
          </p>
        )}
        <div className="actions">
          <Button onClick={p.close} disabled={p.busy}>
            Cancelar
          </Button>
          <Button kind="primary" type="submit" disabled={p.busy}>
            {p.busy ? 'Entrando…' : 'Entrar'}
          </Button>
        </div>
      </form>
    </Dialog>
  );
}
