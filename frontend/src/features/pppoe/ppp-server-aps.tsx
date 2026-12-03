import { InterfaceAPAction } from '../equipment/interface-aps';
import type { PPPEntry } from '../../platform/wails/ppp-catalog';
import { DeviceLink } from '../../shared/ui/ResourceLink';
export function PPPServerAPs(p: {
  entry: PPPEntry;
  context: {
    profile: string;
    activation: string;
    openEquipment?: (id: string) => void;
  };
  changed: () => void;
}) {
  const { entry, context } = p;
  return (
    <>
      {entry.ap_devices
        ? Object.entries(entry.ap_devices).map(([id, name], i) => (
            <span key={id}>
              {i > 0 ? ', ' : ''}
              <DeviceLink id={id} name={name} onOpen={context.openEquipment} />
            </span>
          ))
        : entry.aps?.join(', ')}{' '}
      <InterfaceAPAction
        profile={context.profile}
        activation={context.activation}
        concentrator={entry.device_id}
        name={entry.concentrator}
        iface={entry.interface || ''}
        linked={Boolean(entry.aps?.length)}
        changed={p.changed}
      />
    </>
  );
}
