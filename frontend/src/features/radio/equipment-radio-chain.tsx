import { createPortal } from 'react-dom';
import { CPELinkBanner } from './cpe-link-banner';
import { pppoeAPI } from '../../platform/wails/presentation';
import { EquipmentChain } from '../equipment/equipment-chain';
import { sessionsForLogin } from '../pppoe/session-by-login';
import type { RadioEquipmentState } from './radio-equipment-state';
import { bindingsForAP } from './ap-interface-bindings';

export function EquipmentRadioChain({
  state,
  linkHost,
}: {
  state: RadioEquipmentState;
  linkHost?: HTMLElement | null;
}) {
  const link = state.radio.view?.link;
  const { profile, activation, device, devices, openSession, openEquipment } =
    state;
  const peers = apConcentratorPeers(state);
  async function followLogin() {
    if (!link?.login || !openSession) return;
    const concentrator = link.concentrator_id;
    try {
      const result = await pppoeAPI.current(profile, activation, concentrator);
      const observation = result.data?.current?.observation_id;
      if (
        result.code !== 'OK' ||
        result.profile_id !== profile ||
        result.activation_id !== activation ||
        !observation
      ) {
        state.radio.setError('A sessão vinculada está indisponível.');
        return;
      }
      const [row] = await sessionsForLogin(
        { profile, activation, concentrator, login: link.login },
        observation,
      );
      if (!row) {
        state.radio.setError(
          'O login vinculado não apareceu na última leitura.',
        );
        return;
      }
      openSession({
        deviceID: concentrator,
        observation,
        row: row.row_id,
        login: row.login,
        enlaceEntry: 'client',
      });
    } catch {
      state.radio.setError('Não foi possível abrir a sessão vinculada.');
    }
  }
  return (
    <>
      {linkHost &&
        createPortal(
          <CPELinkBanner
            state={state}
            followLogin={() => void followLogin()}
          />,
          linkHost,
        )}
      <EquipmentChain
        device={device}
        devices={[...(devices || []), ...peers]}
        link={link}
        apConcentrators={peers.map((row) => row.id)}
        open={openEquipment || (() => {})}
        login={
          link?.login
            ? {
                name: link.login,
                open: openSession && (() => void followLogin()),
              }
            : undefined
        }
      />
    </>
  );
}

function apConcentratorPeers(state: RadioEquipmentState) {
  const observed = state.radio.view?.ap_concentrators || [];
  const bindings = state.apBindings?.view;
  const mapped =
    bindings?.code === 'OK'
      ? bindingsForAP(bindings.data?.interface_aps || [], state.device.id)
      : state.radio.view?.interface_aps || [];
  const peers = new Map(
    observed.map((row) => [row.id, { id: row.id, name: row.name }]),
  );
  for (const row of mapped) {
    const id = row.concentrator_id;
    peers.set(id, {
      id,
      name: row.concentrator_name || peers.get(id)?.name || id,
    });
  }
  return [...peers.values()];
}
