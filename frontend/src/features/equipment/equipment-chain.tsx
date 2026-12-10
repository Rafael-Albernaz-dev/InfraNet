import { Fragment } from 'react';
import type { Device } from './equipment-api';
import type { RadioLink } from './radio-api';
import { RadioRoles } from './radio-contract';
import { equipmentType } from './equipment-layout';
import { DeviceLink, SessionLink } from '../../shared/ui/ResourceLink';

function PeerChainItem({
  label,
  id,
  empty = 'Sem vínculo',
  devices,
  open,
}: {
  label: string;
  id?: string;
  empty?: string;
  devices: Pick<Device, 'id' | 'name'>[];
  open: (id: string) => void;
}) {
  if (!id)
    return (
      <span className="elo off">
        {label}: {empty}
      </span>
    );
  const name =
    devices.find((d) => d.id === id)?.name || 'Equipamento vinculado';
  return (
    <DeviceLink as="link" className="elo" id={id} name={name} onOpen={open}>
      {label}: {name}
    </DeviceLink>
  );
}

function chainItemsForDevice(p: {
  device: Device;
  devices: Pick<Device, 'id' | 'name'>[];
  link?: RadioLink;
  open: (id: string) => void;
  login?: { name: string; open?: () => void };
  onSession?: boolean;
  apConcentrators: string[];
}) {
  const { device, devices, link, open, login, onSession, apConcentrators } = p;
  const own = (
    <span className="elo cur" aria-current="page">
      ● {equipmentType(device.role)}: {device.name}
    </span>
  );
  if (device.role === RadioRoles.cpe) {
    return [
      <PeerChainItem
        key="conc"
        label="Concentrador"
        id={link?.concentrator_id}
        devices={devices}
        open={open}
      />,
      <PeerChainItem
        key="peer-ap"
        label="AP"
        id={link?.ap_id}
        devices={devices}
        open={open}
      />,
      <LoginChainItem
        key="login"
        name={login?.name || link?.login}
        concentratorId={link?.concentrator_id || ''}
        ip=""
        cpeId={device.id}
        open={login?.open}
        current={onSession}
      />,
      onSession ? (
        <PeerChainItem
          key="peer-cpe"
          label="CPE"
          id={device.id}
          devices={devices}
          open={open}
        />
      ) : (
        own
      ),
      <span className="elo off" key="rot">
        Roteador: Ainda não existe (L-ROT)
      </span>,
    ];
  }
  if (device.role === RadioRoles.ap) {
    const ids = apConcentrators.length
      ? apConcentrators
      : [link?.concentrator_id];
    const peers = ids.map((id) => (
      <PeerChainItem
        key={id || 'conc'}
        label="Concentrador"
        empty="Interface não ligada"
        id={id}
        devices={devices}
        open={open}
      />
    ));
    return [...peers, own];
  }
  return [own];
}

export function EquipmentChain({
  device,
  devices,
  link,
  open,
  login,
  onSession,
  apConcentrators = [],
}: {
  device: Device;
  devices: Pick<Device, 'id' | 'name'>[];
  link?: RadioLink;
  open: (id: string) => void;
  login?: { name: string; open?: () => void };
  onSession?: boolean;
  apConcentrators?: string[];
}) {
  const items = chainItemsForDevice({
    device,
    devices,
    link,
    open,
    login,
    onSession,
    apConcentrators,
  });
  return (
    <>
      <span>Cadeia:</span>
      {items.map((item, i) => (
        <Fragment key={i}>
          {i > 0 && ' › '}
          {item}
        </Fragment>
      ))}
    </>
  );
}

function LoginChainItem({
  name,
  concentratorId,
  ip,
  cpeId,
  open,
  current,
}: {
  name?: string;
  concentratorId: string;
  ip: string;
  cpeId: string;
  open?: () => void;
  current?: boolean;
}) {
  if (!name) return <span className="elo off">Login: Sem vínculo</span>;
  if (current)
    return (
      <span className="elo cur" aria-current="page">
        Login: {name}
      </span>
    );
  return open ? (
    <SessionLink
      className="elo link-control"
      session={{
        login: name,
        ip,
        concentratorId,
        cpeId,
        online: true,
      }}
      onOpen={open}
    >
      Login: {name}
    </SessionLink>
  ) : (
    <span className="elo">Login: {name}</span>
  );
}
