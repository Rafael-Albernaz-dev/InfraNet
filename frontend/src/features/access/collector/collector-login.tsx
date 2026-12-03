import { useState, type FormEvent, type ReactNode } from 'react';
import { ProductBrand } from '../../../shared/ui/ProductBrand';
import { Button } from '../../../shared/ui/Button';
import { Field } from '../../../shared/ui/Field';

type Join = (server: string, code: string, password: string) => void;
export type CollectorLoginProps = {
  theme?: string;
  busy: boolean;
  error: string;
};

function CollectorAccessCard(
  p: CollectorLoginProps & {
    title: string;
    subtitle: string;
    children: ReactNode;
  },
) {
  return (
    <div data-theme={p.theme || 'light'}>
      <div className="login">
        <div className="lg-card">
          <div className="lg-brand">
            <ProductBrand />
          </div>
          <div className="lg-corpo">
            <h1 className="lg-title">{p.title}</h1>
            <p className="lg-sub">{p.subtitle}</p>
            {p.children}
            {p.error && (
              <p className="msg-erro" role="alert">
                {p.error}
              </p>
            )}
          </div>
        </div>
      </div>
    </div>
  );
}

export function CollectorJoinScreen(
  p: CollectorLoginProps & {
    join: Join;
    back: () => void;
    existingHost?: string;
  },
) {
  const [host, setHost] = useState(p.existingHost || '');
  const [code, setCode] = useState('');
  return (
    <CollectorAccessCard
      {...p}
      error=""
      title="Entrar no coletor da empresa"
      subtitle="Use o código que o administrador te passou. A VPN da empresa precisa estar ligada."
    >
      <CollectorPasswordForm
        busy={p.busy}
        label={p.existingHost ? 'Sua senha no coletor' : 'Crie sua senha'}
        action="Entrar no coletor"
        submit={(password) => p.join(host.trim(), code.trim(), password)}
        fields={
          <>
            <Field
              label="Servidor"
              required
              value={host}
              onChange={(e) => setHost(e.target.value)}
            />
            <Field
              label="Código de convite"
              required
              value={code}
              onChange={(e) => setCode(e.target.value)}
            />
            {p.error && (
              <p className="msg-erro" role="alert">
                {p.error}
              </p>
            )}
          </>
        }
        note="O nome de usuário vem do convite. Este computador fica registrado no coletor com uma chave própria."
      />
      <p className="lg-alt">
        <Button className="link-control" disabled={p.busy} onClick={p.back}>
          Voltar ao login
        </Button>
      </p>
    </CollectorAccessCard>
  );
}

export function CollectorProvisionalScreen(
  p: CollectorLoginProps & { user: string; save: (password: string) => void },
) {
  return (
    <CollectorAccessCard
      {...p}
      title="Crie sua senha"
      subtitle={`${p.user} · a senha provisória vale só para este acesso. Mínimo de 8 caracteres.`}
    >
      <CollectorPasswordForm
        busy={p.busy}
        label="Nova senha"
        action="Salvar e entrar"
        submit={p.save}
      />
    </CollectorAccessCard>
  );
}

function CollectorPasswordForm(p: {
  fields?: ReactNode;
  note?: string;
  label: string;
  action: string;
  busy: boolean;
  submit: (password: string) => void;
}) {
  const [password, setPassword] = useState('');
  const [confirmation, setConfirmation] = useState('');
  const [error, setError] = useState('');
  const submit = (e: FormEvent) => {
    e.preventDefault();
    if (p.busy) return;
    if (password !== confirmation) {
      setError('As senhas não conferem.');
      return;
    }
    setError('');
    p.submit(password);
    setPassword('');
    setConfirmation('');
  };
  return (
    <form onSubmit={submit}>
      {p.fields}
      <Field
        label={p.label}
        type="password"
        autoComplete="new-password"
        required
        minLength={8}
        maxLength={128}
        value={password}
        onChange={(e) => setPassword(e.target.value)}
      />
      <Field
        label="Confirmar senha"
        type="password"
        autoComplete="new-password"
        required
        minLength={8}
        maxLength={128}
        value={confirmation}
        onChange={(e) => setConfirmation(e.target.value)}
      />
      {p.note && <p className="lg-sub">{p.note}</p>}
      {error && <p role="alert">{error}</p>}
      <Button className="lg-btn" type="submit" disabled={p.busy}>
        {p.busy ? 'Aguarde…' : p.action}
      </Button>
    </form>
  );
}
