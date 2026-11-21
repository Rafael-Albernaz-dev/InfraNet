import { SummaryValues } from '../equipment/equipment-summary-common';
import { EquipmentStateLabel } from '../equipment/equipment-state-label';
import { RadioCPEClient } from './radio-cpe-client';
import type { RadioEquipmentState } from './radio-equipment-state';

export function RadioCPEAccessSummary({
  state,
}: {
  state: RadioEquipmentState;
}) {
  const { device, devices, radio } = state;
  const link = radio.view?.link;
  const ap = devices?.find((candidate) => candidate.id === link?.ap_id);
  return (
    <div className="grid">
      <SummaryValues
        title="Equipamento"
        source="cadastro local"
        rows={[
          ['Nome', device.name],
          ['Estado', <EquipmentStateLabel device={device} />],
          ['IP', device.address],
        ]}
      />
      {ap && (
        <SummaryValues
          title="Rádio"
          source="Enlace"
          rows={[
            ['AP', ap.name],
            ['Interface', link?.interface],
          ]}
        />
      )}
      {link?.concentrator_id && <RadioCPEClient state={state} summary />}
    </div>
  );
}
