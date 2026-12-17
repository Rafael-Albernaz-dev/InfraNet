import { AccessForm } from './access-fields';
import { AccessProps, useAccessFields } from './use-access-fields';
import { RecoveryActions } from './recovery-actions';
import { Button } from '../../shared/ui/Button';
import { ProductBrand } from '../../shared/ui/ProductBrand';
import { RecoveryCode } from '../../shared/ui/RecoveryCode';
import { useEffect, useState } from 'react';
import { CollectorJoinScreen } from './collector/collector-login';
import { useCollectorJourney } from './collector/collector-journey-context';

export function AccessScreen(p: AccessProps) {
  const s = useAccessFields(p);
  const [join, setJoin] = useState(false);
  if (!p.connected) return <Opening theme={p.theme} />;
  if (join && p.joinCollector) {
    return (
      <CollectorJoinScreen
        {...p}
        join={p.joinCollector}
        existingHost={p.collectorHost}
        back={() => {
          p.contextChanged?.();
          setJoin(false);
        }}
      />
    );
  }
  const [title, subtitle] = accessCopy(p, s.mode);
  const welcome = p.setup && !p.recovery && s.mode === 'login';
  return (
    <div data-theme={p.theme || 'light'}>
      {p.setTheme && (
        <div className="tema" role="group" aria-label="Tema da interface">
          {[
            ['light', 'Claro'],
            ['dark', 'Escuro'],
          ].map(([theme, text]) => (
            <Button
              key={theme}
              aria-pressed={(p.theme || 'light') === theme}
              onClick={() => p.setTheme?.(theme)}
            >
              {text}
            </Button>
          ))}
        </div>
      )}
      <div className="login">
        <div className="lg-card">
          <div className="lg-brand">
            <ProductBrand />
          </div>
          <div className="lg-corpo">
            <h1 className="lg-title">
              {welcome ? 'Bem-vindo ao InfraNet' : title}
            </h1>
            {subtitle && <p className="lg-sub">{subtitle}</p>}
            <AccessFormOrRecovery p={p} s={s} welcome={welcome} />
            <AccessChoices
              p={p}
              s={s}
              welcome={welcome}
              legacyJoin={() => setJoin(true)}
            />
            <AccessMessages p={p} s={s} welcome={welcome} />
          </div>
        </div>
      </div>
    </div>
  );
}

type AccessState = {
  p: AccessProps;
  s: ReturnType<typeof useAccessFields>;
  welcome: boolean;
};

function AccessMessages({ p, s, welcome }: AccessState) {
  const error = p.error || s.localError;
  const showError = s.mode !== 'login' || welcome || p.recovery;
  return (
    <>
      {showError && error && <p role="alert">{error}</p>}
      {!!p.logoutPending && (
        <p role="status">
          Saída neste computador concluída. A confirmação de {p.logoutPending}{' '}
          coletor(es) está pendente.
        </p>
      )}
    </>
  );
}

function AccessChoices({
  p,
  s,
  welcome,
  legacyJoin,
}: AccessState & { legacyJoin: () => void }) {
  const journey = useCollectorJourney();
  if (p.recovery || s.mode !== 'login' || p.loginChoice) return null;
  function open(next: 'admin' | 'invite') {
    if (journey) return journey.open(next);
    if (next === 'admin') return s.change('register');
    p.contextChanged?.();
    legacyJoin();
  }
  return (
    <FirstAccess
      welcome={welcome}
      open={open}
      busy={p.busy}
      adminAvailable={!!journey || p.setup}
      inviteAvailable={!!journey || !!p.joinCollector}
    />
  );
}

function AccessFormOrRecovery({
  p,
  s,
  welcome,
}: {
  p: AccessProps;
  s: ReturnType<typeof useAccessFields>;
  welcome: boolean;
}) {
  if (!p.recovery) {
    if (welcome) return null;
    if (p.loginChoice && s.mode === 'login') return p.loginChoice;
    return <AccessForm p={p} s={s} />;
  }
  return (
    <>
      <RecoveryCode value={p.recovery} />
      <RecoveryActions busy={p.busy} />
      <Button
        className="lg-btn"
        disabled={p.busy}
        onClick={() => {
          p.acknowledge();
          s.finish();
        }}
      >
        Guardei meu código
      </Button>
    </>
  );
}

function accessCopy(p: AccessProps, mode: string): [string, string] {
  if (p.recovery) return ['Guarde seu código', 'Ele aparece só agora.'];
  switch (mode) {
    case 'register':
      return [
        'Criar conta',
        'A conta fica só neste computador. Senha com no mínimo 8 caracteres.',
      ];
    case 'recover':
      return [
        'Recuperar acesso',
        'Use seu código e escolha uma senha nova, com no mínimo 8 caracteres.',
      ];
    case 'reset':
      return [
        'Redefinir conta',
        'Empresas, equipamentos e credenciais continuam aqui.',
      ];
    default:
      return ['Entrar', ''];
  }
}

function Opening({ theme }: { theme?: string }) {
  const [slow, setSlow] = useState(false);
  useEffect(() => {
    const timer = setTimeout(() => setSlow(true), 15000);
    return () => clearTimeout(timer);
  }, []);
  return (
    <div data-theme={theme || 'light'}>
      <div className="login">
        <div className="lg-card lg16">
          <div className="lg-brand">
            <ProductBrand />
          </div>
          <div className="lg-corpo">
            <div
              className={slow ? 'barra16 lenta' : 'barra16'}
              role="progressbar"
              aria-label="Abrindo o InfraNet"
            >
              <i />
            </div>
            <p className="lg16-linha" role="status">
              {slow
                ? 'O serviço local ainda não respondeu. Ele pode estar sendo atualizado; o InfraNet tenta de novo sozinho.'
                : 'Abrindo o InfraNet…'}
            </p>
          </div>
        </div>
      </div>
    </div>
  );
}

function FirstAccess(p: {
  adminAvailable: boolean;
  inviteAvailable: boolean;
  welcome: boolean;
  busy: boolean;
  open: (journey: 'admin' | 'invite') => void;
}) {
  const admin = 'Para quem vai instalar o InfraNet na empresa.';
  const invite =
    'Recebeu um convite do administrador? Ele traz a empresa, o servidor e o seu usuário.';
  const create = (
    <Button
      className={p.welcome ? 'lg-btn' : 'link-control'}
      title={admin}
      disabled={p.busy || !p.adminAvailable}
      onClick={() => p.open('admin')}
    >
      Criar conta de administrador
    </Button>
  );
  const join = (
    <Button
      className={p.welcome ? 'lg-btn2' : 'link-control'}
      title={invite}
      disabled={p.busy || !p.inviteAvailable}
      onClick={() => p.open('invite')}
    >
      Entrar com convite
    </Button>
  );
  if (!p.welcome)
    return (
      <p className="lg16-links">
        {create}
        <span aria-hidden="true">·</span>
        {join}
      </p>
    );
  return (
    <>
      {create}
      <p className="lg16-dica">{admin}</p>
      {join}
      <p className="lg16-dica">
        Para quem recebeu um convite do administrador.
      </p>
    </>
  );
}
