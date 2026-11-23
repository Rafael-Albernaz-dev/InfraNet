import { useState } from 'react';
import { Button } from '../../shared/ui/Button';
import type { RadioLink } from '../equipment/radio-api';
import type { RadioEquipmentState } from './radio-equipment-state';
import { SwitchCPELogin } from './cpe-switch-login';
import { DropCPELink } from './drop-cpe-link';

export function CPELinkBanner({
  state,
  followLogin,
}: {
  state: RadioEquipmentState;
  followLogin: () => void;
}) {
  const [operation, setOperation] = useState('');
  const [switching, setSwitching] = useState(false);
  const link = state.radio.view?.link;
  if (state.loading) return null;
  if (!link)
    return (
      <p className="note">Sem vínculo. Esta CPE não segue nenhum login.</p>
    );
  const ap = state.devices?.find((device) => device.id === link.ap_id);
  return (
    <div className="row between cpe-link-banner">
      <span>
        {link.login ? (
          <>
            Vinculada ao login{' '}
            <a
              href={'#sessao/' + encodeURIComponent(link.login)}
              onClick={(event) => {
                event.preventDefault();
                followLogin();
              }}
            >
              {link.login}
            </a>{' '}
          </>
        ) : (
          'Vinculada '
        )}
        no{' '}
        <a
          href={'#ficha/' + encodeURIComponent(link.ap_id)}
          onClick={(event) => {
            event.preventDefault();
            state.openEquipment?.(link.ap_id);
          }}
        >
          {ap?.name || 'AP vinculado'}
        </a>{' '}
        pelo MAC {link.mac} · {linkOrigin(link)}
      </span>
      <div className="actions">
        {link.login && (
          <Button disabled={state.blocked} onClick={() => setSwitching(true)}>
            Trocar login
          </Button>
        )}
        <Button
          disabled={state.blocked}
          onClick={() => setOperation(crypto.randomUUID())}
        >
          Desvincular
        </Button>
      </div>
      {operation && (
        <DropCPELink
          target={{
            profile: state.profile,
            activation: state.activation,
            revision: state.currentDevice.revision,
            openEquipment: state.openEquipment,
            onDropped: () =>
              state.radio.setView((old) => old && { ...old, link: undefined }),
          }}
          link={link}
          operation={operation}
          close={() => setOperation('')}
        />
      )}
      {switching && (
        <SwitchCPELogin
          target={{
            profile: state.profile,
            activation: state.activation,
            revision: state.currentDevice.revision,
            onLinked: (next) =>
              state.radio.setView((old) => old && { ...old, link: next }),
            onDevice: state.setCurrentDevice,
          }}
          link={link}
          close={() => setSwitching(false)}
        />
      )}
    </div>
  );
}

function linkOrigin(link: RadioLink) {
  if (link.origin === 'enlace') {
    const at = new Date(link.confirmed_at);
    if (!Number.isFinite(at.getTime())) return 'pelo Enlace';
    return (
      'pelo Enlace em ' +
      at
        .toLocaleString('pt-BR', {
          day: '2-digit',
          month: '2-digit',
          hour: '2-digit',
          minute: '2-digit',
        })
        .replace(',', '')
    );
  }
  return link.origin === 'manual' ? 'vinculada agora' : 'confirmado pelo MAC';
}
