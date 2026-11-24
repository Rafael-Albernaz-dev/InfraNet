import { Fragment } from 'react';
import type { Device } from './equipment-api';
import type { RadioLink } from './radio-api';
import { RadioRoles } from './radio-contract';
import { equipmentType } from './equipment-layout';
import { Button } from '../../shared/ui/Button';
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
  const own = (
    <span className="elo cur" aria-current="page">
      ● {equipmentType(device.role)}: {device.name}
    </span>
  );
  const peer = (label: string, id?: string) =>
    id ? (
      <a
        className="elo"
        href={'#ficha/' + encodeURIComponent(id)}
        onClick={(e) => {
          e.preventDefault();
          open(id);
        }}
      >
        {label}:{' '}
        {devices.find((d) => d.id === id)?.name || 'Equipamento vinculado'}
      </a>
    ) : (
      <span className="elo off">{label}: Sem vínculo</span>
    );
  const apPeer =
    apConcentrators.length > 1 ? (
      <span className="elo">Concentrador: múltiplos</span>
    ) : (
      peer('Concentrador', apConcentrators[0] || link?.concentrator_id)
    );
  const items =
    device.role === RadioRoles.cpe
      ? [
          peer('Concentrador', link?.concentrator_id),
          peer('AP', link?.ap_id),
          <LoginChainItem
            name={login?.name || link?.login}
            open={login?.open}
            current={onSession}
          />,
          onSession ? peer('CPE', device.id) : own,
          <span className="elo off">Roteador: Ainda não existe (L-ROT)</span>,
        ]
      : device.role === RadioRoles.ap
        ? [apPeer, own]
        : [own];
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
  open,
  current,
}: {
  name?: string;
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
    <Button className="elo link-control" onClick={open}>
      Login: {name}
    </Button>
  ) : (
    <span className="elo">Login: {name}</span>
  );
}
