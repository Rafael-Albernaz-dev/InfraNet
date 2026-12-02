import { AccessForm } from './access-fields';
import { AccessProps, useAccessFields } from './use-access-fields';
import { RecoveryActions } from './recovery-actions';
import { Button } from '../../shared/ui/Button';
import { ProductBrand } from '../../shared/ui/ProductBrand';
import { RecoveryCode } from '../../shared/ui/RecoveryCode';
import { useState } from 'react';
import { CollectorJoinScreen } from './collector/collector-login';
import { useCollectorJourney } from './collector/collector-journey-context';

export function AccessScreen(p: AccessProps) {
  const s = useAccessFields(p);
  const journey = useCollectorJourney();
  const [join, setJoin] = useState(false);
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
  const [title, subtitle] = accessCopy(p, s.mode, !!journey);
  const welcome =
    !!journey && p.setup && p.connected && !p.recovery && s.mode === 'login';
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
            <p className="lg-sub">
              {welcome
                ? 'Cada empresa é uma rede, coletada num servidor da empresa (24 h, para a equipe toda) ou neste computador.'
                : subtitle}
            </p>
            <AccessFormOrRecovery p={p} s={s} welcome={welcome} />
            <AccessChoices
              p={p}
              mode={s.mode}
              welcome={welcome}
              legacyJoin={() => setJoin(true)}
            />
            {(p.error || s.localError) && (
              <p role="alert">{p.error || s.localError}</p>
            )}
            {!!p.logoutPending && (
              <p role="status">
                Saída neste computador concluída. A confirmação de{' '}
                {p.logoutPending} coletor(es) está pendente.
              </p>
            )}
            {!p.connected && <p role="status">Aguardando serviço local</p>}
          </div>
        </div>
      </div>
    </div>
  );
}

function AccessChoices({
  p,
  mode,
  welcome,
  legacyJoin,
}: {
  p: AccessProps;
  mode: string;
  welcome: boolean;
  legacyJoin: () => void;
}) {
  const journey = useCollectorJourney();
  if (journey) {
    return !p.recovery && mode === 'login' ? (
      <FirstAccess welcome={welcome} open={journey.open} busy={p.busy} />
    ) : null;
  }
  return <CollectorInviteLink p={p} show={legacyJoin} />;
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

function accessCopy(
  p: AccessProps,
  mode: string,
  collector: boolean,
): [string, string] {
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
      return ['Entrar', loginSubtitle(p.collectorHost, collector)];
  }
}

function loginSubtitle(host: string | undefined, collector: boolean) {
  if (collector)
    return 'Use o seu usuário do InfraNet. Depois aparecem as empresas dele.';
  return host
    ? `Use sua conta no coletor da empresa (${host}).`
    : 'Use a conta local deste computador.';
}

function FirstAccess(p: {
  welcome: boolean;
  busy: boolean;
  open: (journey: 'admin' | 'invite') => void;
}) {
  return (
    <div className="collector-first-access">
      {!p.welcome && <p className="collector-first-divider">Primeira vez?</p>}
      <Button disabled={p.busy} onClick={() => p.open('admin')}>
        Criar conta de administrador
      </Button>
      <p className="lg-sub">Para quem vai instalar o InfraNet na empresa.</p>
      <Button disabled={p.busy} onClick={() => p.open('invite')}>
        Entrar com convite
      </Button>
      <p className="lg-sub">
        O convite traz a empresa, o servidor e o seu usuário.
      </p>
    </div>
  );
}

function CollectorInviteLink({
  p,
  show,
}: {
  p: AccessProps;
  show: () => void;
}) {
  if (!p.joinCollector || p.recovery) return null;
  return (
    <p className="lg-alt">
      <Button
        className="link-control"
        disabled={p.busy}
        onClick={() => {
          p.contextChanged?.();
          show();
        }}
      >
        Tenho um código de convite
      </Button>
    </p>
  );
}
