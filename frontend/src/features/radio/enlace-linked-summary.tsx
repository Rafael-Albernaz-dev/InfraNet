import { DataBlock } from '../../shared/ui/DataBlock';
import { Button } from '../../shared/ui/Button';
import { DeviceLink } from '../../shared/ui/ResourceLink';
import { KeyValues } from '../../shared/ui/KeyValues';
import { FieldValue } from '../../shared/format/field-value';
import { useWorkspace } from '../../shared/workspace-context';
import { PPPReadingAge } from '../pppoe/ppp-reading-age';
import type { EnlaceView, RadioLink } from '../equipment/radio-api';
import type { RadioLinkPanelProps } from './radio-link-props';
import { radioMetric } from './radio-table-format';

export function CompactLinkedEnlace({
  panel,
  view,
  link,
}: {
  panel: RadioLinkPanelProps;
  view: EnlaceView;
  link: RadioLink;
}) {
  const workspace = useWorkspace();
  const name = (id: string) => workspace?.resolveDeviceTarget?.(id)?.name || id;
  const signal = view.station_signal?.rx;
  const metrics = view.station?.metrics || [];
  const ccq = radioMetric(metrics, 'ccq') ?? radioMetric(metrics, 'ccq_tx');
  return (
    <DataBlock
      title="Enlace"
      source="cadastro local"
      age={<PPPReadingAge at={view.station_observed_at || link.confirmed_at} />}
      actions={
        panel.onOpenLink && (
          <Button onClick={panel.onOpenLink}>Ver enlace</Button>
        )
      }
      data={{
        state: 'ready',
        content: (
          <KeyValues
            rows={[
              [
                'AP',
                <DeviceLink
                  id={link.ap_id}
                  name={name(link.ap_id)}
                  as="link"
                  onOpen={panel.onOpenEquipment}
                />,
              ],
              [
                'CPE',
                <DeviceLink
                  id={link.cpe_id}
                  name={name(link.cpe_id)}
                  as="link"
                  onOpen={panel.onOpenEquipment}
                />,
              ],
              [
                'Sinal · CCQ',
                <>
                  <FieldValue
                    value={signal == null ? undefined : `${signal} dBm`}
                    reason="Sem sinal observado"
                  />{' '}
                  ·{' '}
                  <FieldValue
                    value={ccq == null ? undefined : `${ccq.value} %`}
                    reason="Sem CCQ observado"
                  />
                </>,
              ],
            ]}
          />
        ),
      }}
    />
  );
}
