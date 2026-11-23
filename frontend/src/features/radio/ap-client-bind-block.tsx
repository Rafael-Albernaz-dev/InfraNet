import type { RadioClient } from '../equipment/radio-api';
import { DataBlock } from '../../shared/ui/DataBlock';
import { KeyValues } from '../../shared/ui/KeyValues';
import { BindCPE } from './cpe-bind-dialog';
import { cpeBindTarget } from './cpe-bind-target';
import type { ClientContext } from './radio-ap-client';

export function APClientBindBlock({
  client,
  state,
}: {
  client: RadioClient;
  state: ClientContext;
}) {
  if (client.cpe_id) return null;
  const target = cpeBindTarget(client, state.device.id, state.device.name);
  return (
    <DataBlock
      title="Vincular a CPE"
      source="local"
      age="agora"
      data={{
        state: 'ready',
        content: (
          <>
            <KeyValues
              rows={[
                [
                  'AP',
                  <>
                    <a
                      href={'#ficha/' + encodeURIComponent(state.device.id)}
                      onClick={(event) => {
                        event.preventDefault();
                        state.openEquipment?.(state.device.id);
                      }}
                    >
                      {state.device.name}
                    </a>{' '}
                    · {client.interface}
                  </>,
                ],
                ['MAC no AP', client.mac],
                [
                  'Login',
                  client.login ? (
                    <>
                      {client.login} ·{' '}
                      <span className="st-on">caller-id confere</span>
                    </>
                  ) : (
                    'Login não achado'
                  ),
                ],
                [
                  'IP para entrar',
                  client.session?.address ? (
                    <>
                      {client.session.address}
                      <span className="muted">
                        {' '}
                        · o da sessão; segue o login
                      </span>
                    </>
                  ) : (
                    'Informe o IP de gerência'
                  ),
                ],
              ]}
            />
            {target && (
              <BindCPE
                profile={state.profile}
                activation={state.activation}
                label="Vincular a CPE"
                target={target}
                openEquipment={state.openEquipment}
              />
            )}
            <p className="muted">
              Um clique: o app entra na antena e só vincula se o MAC da WLAN
              lido nela for o mesmo visto no AP.
            </p>
          </>
        ),
      }}
    />
  );
}
