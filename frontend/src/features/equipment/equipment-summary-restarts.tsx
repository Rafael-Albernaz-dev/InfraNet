import { useState } from 'react';
import type { DataState } from '../../shared/ui/DataBlock';
import type { Device } from './equipment-api';
import { useEquipmentSnapshot } from './equipment-snapshot';
import { formatLastReboot } from './equipment-reading-format';
import { DataBlock } from '../../shared/ui/DataBlock';
import { KeyValues } from '../../shared/ui/KeyValues';
import { DeviceLink } from '../../shared/ui/ResourceLink';
import { useWorkspace } from '../../shared/workspace-context';
export function EquipmentSummaryRestarts(p: {
  profile: string;
  activation: string;
  device: Device;
}) {
  const ws = useWorkspace();
  const [refresh, bump] = useState(0);
  const snapshot = useEquipmentSnapshot(
    p.profile,
    p.activation,
    p.device.id,
    p.device.revision,
    refresh,
  );
  const r = snapshot?.rows.find((row) => row.kind === 'restarts');
  return (
    <DataBlock
      title="Reinícios"
      source="coleta local"
      actions={
        ws?.openRoute && (
          <DeviceLink
            id={p.device.id}
            name={p.device.name}
            tab="Log"
            subTab="Histórico"
            as="link"
          >
            Ver eventos
          </DeviceLink>
        )
      }
      note="Contado quando o tempo ligado volta a zero."
      data={restartData(
        snapshot,
        <KeyValues
          rows={[
            ['Último', formatLastReboot(p.device)],
            ['Últimos 7 dias', r?.used ?? 'Não informado nesta leitura'],
            ['Últimos 30 dias', r?.size ?? 'Não informado nesta leitura'],
          ]}
        />,
        () => bump((n) => n + 1),
      )}
    />
  );
}
function restartData(
  snapshot: ReturnType<typeof useEquipmentSnapshot>,
  content: React.ReactNode,
  retry: () => void,
): DataState {
  if (!snapshot) return { state: 'loading' };
  if (snapshot.failed)
    return {
      state: 'failed',
      reason: 'Falhou a leitura salva',
      technical: 'Projeção local indisponível',
      retry,
    };
  return { state: 'ready', content };
}
