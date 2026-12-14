import { FieldValue } from '../../shared/format/field-value';
import { DataBlock } from '../../shared/ui/DataBlock';
import { KeyValues } from '../../shared/ui/KeyValues';
import { DeviceLink } from '../../shared/ui/ResourceLink';
import type { RadioReading } from '../equipment/radio-api';
import type { RadioEquipmentState } from './radio-equipment-state';

export function APEquipmentLinks({
  state,
}: {
  state: RadioEquipmentState & { reading: RadioReading };
}) {
  const above = parentConcentrators(state);
  const cpes = connectedCpes(state, state.reading);
  return (
    <DataBlock
      title="Equipamentos ligados"
      source="cadastro local"
      data={{
        state: 'ready',
        content: (
          <KeyValues
            rows={[
              [
                'Acima',
                above.size ? (
                  <EquipmentLinks entries={above} />
                ) : (
                  <FieldValue reason="Sem concentrador vinculado neste AP" />
                ),
              ],
              [
                'Abaixo',
                <FieldValue reason="Sem dado de topologia abaixo deste AP" />,
              ],
              [
                'CPEs',
                cpes.size ? (
                  <EquipmentLinks entries={cpes} />
                ) : (
                  <FieldValue reason="Sem CPE vinculada na leitura atual" />
                ),
              ],
            ]}
          />
        ),
      }}
    />
  );
}

function parentConcentrators(state: RadioEquipmentState) {
  const above = new Map<string, string>();
  for (const row of state.radio.view?.ap_concentrators || [])
    above.set(row.id, row.name);
  for (const row of state.apBindings.view?.data?.interface_aps || []) {
    if (row.ap_ids.includes(state.device.id))
      above.set(
        row.concentrator_id,
        row.concentrator_name ||
          state.devices?.find((device) => device.id === row.concentrator_id)
            ?.name ||
          row.concentrator_id,
      );
  }
  return above;
}
function connectedCpes(state: RadioEquipmentState, reading: RadioReading) {
  const cpes = new Map<string, string>();
  for (const row of reading.clients) {
    if (row.cpe_id)
      cpes.set(
        row.cpe_id,
        state.devices?.find((device) => device.id === row.cpe_id)?.name ||
          row.name,
      );
  }
  return cpes;
}

function EquipmentLinks({ entries }: { entries: Map<string, string> }) {
  return (
    <span className="ligados12">
      {Array.from(entries, ([id, name]) => (
        <DeviceLink key={id} id={id} name={name || id} as="link" />
      ))}
    </span>
  );
}
