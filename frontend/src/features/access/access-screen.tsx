import { AccessForm } from './access-fields';
import { AccessProps, useAccessFields } from './use-access-fields';
import { RecoveryActions } from './recovery-actions';
import { Button } from '../../shared/ui/Button';
import { ProductBrand } from '../../shared/ui/ProductBrand';
import { RecoveryCode } from '../../shared/ui/RecoveryCode';
import { useState } from 'react';
import { CollectorJoinScreen } from './collector/collector-login';

export function AccessScreen(p: AccessProps) {
  const s = useAccessFields(p);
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
  const [title, subtitle] = accessCopy(p, s.mode);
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
            <h1 className="lg-title">{title}</h1>
            <p className="lg-sub">{subtitle}</p>
            {p.recovery ? (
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
            ) : (
              <AccessForm s={s} p={p} />
            )}
            <CollectorInviteLink p={p} show={() => setJoin(true)} />
            {(p.error || s.localError) && (
              <p role="alert">{p.error || s.localError}</p>
            )}
            {!p.connected && <p role="status">Aguardando serviço local</p>}
          </div>
        </div>
      </div>
    </div>
  );
}

function collectorLoginSubtitle(host?: string) {
  return host
    ? `Use sua conta no coletor da empresa (${host}).`
    : 'Use a conta local deste computador.';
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
      return ['Entrar', collectorLoginSubtitle(p.collectorHost)];
  }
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
