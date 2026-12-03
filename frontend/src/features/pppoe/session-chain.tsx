import { useEffect, useState } from 'react';
import { equipmentAPI, radioAPI } from '../../platform/wails/presentation';
import type { Device } from '../equipment/equipment-api';
import type { EnlaceView, RadioLink } from '../equipment/radio-api';
import type { SessionIdentity } from '../../shared/session-identity';
import { EquipmentChain } from '../equipment/equipment-chain';
import { DeviceLink } from '../../shared/ui/ResourceLink';

export function SessionChain(p: {
  profile: string;
  activation: string;
  device: Device;
  observation: string;
  row: string;
  login: string;
  caller?: string;
  open?: (id: string) => void;
}) {
  const key = [p.profile, p.activation, p.device.id, p.observation, p.row].join(
    '|',
  );
  const [state, setState] = useState<{
    key: string;
    link?: RadioLink;
    devices: Device[];
  }>();
  const { profile, activation, device, observation, row, login, caller } = p;
  useEffect(() => {
    let alive = true;
    void Promise.resolve()
      .then(async () => {
        const loaded = await loadSessionChain({
          profile,
          activation,
          device,
          observation,
          row,
          login,
          caller,
        });
        if (!alive || !loaded) return;
        const { link, ids } = loaded;
        const results = await Promise.all(
          ids.map((id) => equipmentAPI.get(profile, activation, id)),
        );
        if (
          !alive ||
          results.some(
            (item, index) =>
              item.code !== 'OK' ||
              item.profile_id !== profile ||
              item.activation_id !== activation ||
              item.data?.device?.id !== ids[index],
          )
        )
          return;
        setState({
          key,
          link,
          devices: results.map((item) => item.data!.device!),
        });
      })
      .catch(() => {});
    return () => {
      alive = false;
    };
  }, [key, profile, activation, device, observation, row, login, caller]);
  if (state?.key !== key)
    return (
      <DirectSessionChain device={p.device} login={p.login} open={p.open} />
    );
  const link = state.link;
  if (!link)
    return (
      <DirectSessionChain
        device={p.device}
        login={p.login}
        open={p.open}
        ap={state.devices[0]}
      />
    );
  const cpe = state.devices.find((item) => item.id === link.cpe_id);
  if (!cpe) return null;
  return (
    <div className="chain">
      <EquipmentChain
        device={cpe}
        devices={[p.device, ...state.devices]}
        link={state.link}
        onSession
        open={(id) => p.open?.(id)}
      />
    </div>
  );
}

async function loadSessionChain(p: Parameters<typeof SessionChain>[0]) {
  const { profile, activation, device, observation, row, caller, login } = p;
  const r = await radioAPI.link(
    profile,
    activation,
    device.id,
    observation,
    row,
  );
  if (
    sessionChainReplyMatches(r, profile, activation) &&
    r.data?.link?.cpe_id
  ) {
    const link = r.data.link;
    return { link, ids: [link.cpe_id, link.ap_id].filter(Boolean) };
  }
  if (!caller) return;
  const session_identity: SessionIdentity = { login, caller_id: caller };
  const e = await radioAPI.enlace(profile, activation, {
    device_id: device.id,
    observation_id: observation,
    row_id: row,
    session_identity,
  });
  if (!sessionChainReplyMatches(e, profile, activation)) return;
  return readObservedSessionChain(e.data?.enlace);
}

function readObservedSessionChain(view: EnlaceView | undefined) {
  if (!view || !['ready', 'seen', 'suggested'].includes(view.state)) return;
  if (view.link?.cpe_id)
    return {
      link: view.link,
      ids: [view.link.cpe_id, view.link.ap_id].filter(Boolean),
    };
  const ap = view.choices?.length === 1 ? view.choices[0].ap_id : '';
  if (ap) return { ids: [ap] };
}

function sessionChainReplyMatches(
  reply: Awaited<ReturnType<typeof radioAPI.link>>,
  profile: string,
  activation: string,
) {
  return (
    reply.code === 'OK' &&
    reply.profile_id === profile &&
    reply.activation_id === activation
  );
}

function DirectSessionChain({
  device,
  login,
  open,
  ap,
}: Pick<Parameters<typeof SessionChain>[0], 'device' | 'login' | 'open'> & {
  ap?: Device;
}) {
  return (
    <div className="chain">
      <span>Cadeia:</span>{' '}
      <DeviceLink
        className="elo"
        id={device.id}
        name={device.name}
        device={{
          id: device.id,
          name: device.name,
          address: device.address,
          role: device.role,
          revision: device.revision,
          active: device.active,
          note: device.note,
          inMaintenance: Boolean(device.maintenance),
        }}
        onOpen={open}
      >
        Concentrador: {device.name}
      </DeviceLink>
      {ap && (
        <>
          {' '}
          {' › '}{' '}
          <DeviceLink
            className="elo"
            id={ap.id}
            name={ap.name}
            device={{
              id: ap.id,
              name: ap.name,
              address: ap.address,
              role: ap.role,
              revision: ap.revision,
              active: ap.active,
              note: ap.note,
              inMaintenance: Boolean(ap.maintenance),
            }}
            onOpen={open}
          >
            AP: {ap.name}
          </DeviceLink>
        </>
      )}
      {' › '}
      <span className="elo cur" aria-current="page">
        {ap && '● '}Login: {login}
      </span>
      {ap && (
        <>
          {' '}
          {' › '} <span className="elo off">CPE: sem vínculo</span>
        </>
      )}
    </div>
  );
}
