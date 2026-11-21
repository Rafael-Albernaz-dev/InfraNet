import { SummaryValues } from '../equipment/equipment-summary-common';
import {
  cpeIdentityMismatchLabel,
  equipmentDisplayState,
  searchingState,
} from '../equipment/equipment-access-state';
import { RadioCPEIdentification } from './radio-cpe-identification';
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
  if (equipmentDisplayState(device) === searchingState) {
    const source = devices?.find(
      (candidate) => candidate.id === link?.concentrator_id,
    );
    return (
      <div className="grid">
        <RadioCPEIdentification
          device={device}
          reading={state.reading}
          source="última leitura válida"
        />
        <SummaryValues
          title="Procura"
          source="concentradores"
          rows={[
            ['Login', device.cpe_login?.login],
            ['Último IP desta CPE', device.address],
            ['Quem responde nesse IP', cpeIdentityMismatchLabel(device)],
            [
              'Onde procura',
              source?.name || 'Sessões PPPoE dos concentradores',
            ],
            ['Achou?', 'Ainda não'],
          ]}
        />
      </div>
    );
  }
  return (
    <div className="grid">
      <RadioCPEIdentification device={device} />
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
