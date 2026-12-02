import type { Device } from '../equipment/equipment-api';
import { EquipmentStateLabel } from '../equipment/equipment-state-label';
import { useDisplayNow } from '../equipment/equipment-snapshot';
import { formatDuration } from '../equipment/network-format';

export function InventoryPulseCell({ device }: { device: Device }) {
  const now = useDisplayNow(1000);
  const p = device.pulse;
  const age = p?.checked_at
    ? Math.max(0, (now - Date.parse(p.checked_at)) / 1000)
    : undefined;
  const source = device.cpe_login ? 'Sessão lida' : 'Ping';
  let title = device.cpe_login
    ? 'Ainda sem leitura da sessão'
    : 'Ainda sem ping';
  if (age !== undefined) title = `${source} há ${formatDuration(age)}`;
  return (
    <EquipmentStateLabel device={device} now={now} empty="—" title={title} />
  );
}
