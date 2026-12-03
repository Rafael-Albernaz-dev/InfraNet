import { useState, type FormEvent } from 'react';
import { collectorAPI } from '../../../platform/wails/collector';
import type { Result } from '../../../platform/wails/access';
import { Button } from '../../../shared/ui/Button';
import { Field } from '../../../shared/ui/Field';
import { KeyValues } from '../../../shared/ui/KeyValues';
import { ProductBrand } from '../../../shared/ui/ProductBrand';
import { collectorDate } from './collector-context';

type Preview = Awaited<ReturnType<typeof collectorAPI.previewInvite>>;

export function CollectorInvitation(p: {
  close: () => void;
  accept: (result: Result) => void;
  backLabel: string;
}) {
  const [text, setText] = useState('');
  const [ticket, setTicket] = useState<Preview>();
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  async function load(file: boolean) {
    setError('');
    setBusy(true);
    try {
      const value = await (file
        ? collectorAPI.readInvite()
        : collectorAPI.previewInvite(text));
      if (value.Code === 'OK') setTicket(value);
      else if (value.Code !== 'CANCELLED') setError(inviteError(value.Code));
    } catch {
      setError('Não foi possível ler o convite.');
    } finally {
      setBusy(false);
    }
  }
  async function enter(password: string) {
    if (!ticket) return;
    setBusy(true);
    setError('');
    try {
      const result = await collectorAPI.join('', ticket.Text, password);
      if (result.code === 'OK') p.accept(result);
      else setError(inviteError(result.code));
    } catch {
      setError(inviteError('SERVICE_UNAVAILABLE'));
    } finally {
      setBusy(false);
    }
  }
  return (
    <div className="login">
      <div className="lg-card">
        <div className="lg-brand">
          <ProductBrand />
        </div>
        <div className="lg-corpo">
          <h1 className="lg-title">Entrar com convite</h1>
          <p className="lg-sub">
            O convite traz a empresa, o servidor e o seu usuário. A VPN da
            empresa precisa estar ligada.
          </p>
          {ticket ? (
            <InvitePassword ticket={ticket} busy={busy} submit={enter} />
          ) : (
            <InviteSource
              text={text}
              change={setText}
              busy={busy}
              load={load}
            />
          )}
          {error && (
            <p className="msg-erro" role="alert">
              {error}
            </p>
          )}
          <p className="lg-alt">
            <Button
              className="link-control"
              disabled={busy}
              onClick={() => {
                if (ticket) {
                  setTicket(undefined);
                  setError('');
                } else p.close();
              }}
            >
              {ticket ? 'Usar outro convite' : p.backLabel}
            </Button>
          </p>
        </div>
      </div>
    </div>
  );
}

function InviteSource(p: {
  text: string;
  change: (text: string) => void;
  busy: boolean;
  load: (file: boolean) => Promise<void>;
}) {
  return (
    <>
      <Button
        className="lg-btn"
        disabled={p.busy}
        onClick={() => void p.load(true)}
      >
        Abrir arquivo de convite…
      </Button>
      <label className="lg-field">
        <span>ou cole o texto do convite</span>
        <textarea
          rows={4}
          maxLength={4096}
          value={p.text}
          onChange={(e) => p.change(e.target.value)}
        />
      </label>
      <Button
        disabled={p.busy || !p.text.trim()}
        onClick={() => void p.load(false)}
      >
        Ler convite
      </Button>
    </>
  );
}

function InvitePassword(p: {
  ticket: Preview;
  busy: boolean;
  submit: (password: string) => Promise<void>;
}) {
  const [password, setPassword] = useState('');
  const [confirm, setConfirm] = useState('');
  const [error, setError] = useState('');
  function submit(event: FormEvent) {
    event.preventDefault();
    if (password !== confirm) {
      setError('As senhas não conferem.');
      return;
    }
    void p.submit(password);
    setPassword('');
    setConfirm('');
  }
  const { ticket } = p;
  return (
    <form onSubmit={submit}>
      <KeyValues
        rows={[
          ['Empresa', ticket.Company],
          ['Servidor', `${ticket.Host}:${ticket.Port}`],
          [
            'Identidade',
            ticket.VerificationCode
              ? `${ticket.Fingerprint} · código ${ticket.VerificationCode}`
              : `${ticket.Fingerprint} · conferida pelo convite`,
          ],
          ['Usuário', ticket.User],
          ['Vale até', collectorDate(ticket.Expires)],
        ]}
      />
      <Field
        label="Crie sua senha"
        type="password"
        autoComplete="new-password"
        required
        minLength={8}
        value={password}
        onChange={(e) => setPassword(e.target.value)}
      />
      <Field
        label="Confirmar senha"
        type="password"
        autoComplete="new-password"
        required
        value={confirm}
        onChange={(e) => setConfirm(e.target.value)}
      />
      <p className="lg-sub">
        {ticket.VerificationCode
          ? 'Compare o código de verificação com quem enviou o convite.'
          : 'Este computador fica registrado no coletor com uma chave própria.'}
      </p>
      {error && (
        <p role="alert" className="msg-erro">
          {error}
        </p>
      )}
      <Button className="lg-btn" type="submit" disabled={p.busy}>
        {p.busy ? 'Entrando…' : 'Entrar'}
      </Button>
    </form>
  );
}

function inviteError(code: string) {
  if (code === 'INVITE_UNAVAILABLE')
    return 'Convite vencido ou já usado. Peça outro ao administrador.';
  if (code === 'TRUST_CHANGED')
    return 'A identidade do servidor é diferente da identidade do convite.';
  if (code === 'SERVICE_UNAVAILABLE')
    return 'Sem acesso ao servidor. Confira se a VPN da empresa está ligada.';
  return 'Convite incompleto ou inválido.';
}
