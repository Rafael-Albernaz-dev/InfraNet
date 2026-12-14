import type { Device } from '../equipment/equipment-api';
import { EquipmentStateLabel } from '../equipment/equipment-state-label';
import { formatDuration } from '../equipment/network-format';

export function InventoryPulseCell({
  device,
  now,
}: {
  device: Device;
  now: number;
}) {
  if (!device.active) return <span className="muted">Inativo</span>;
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
