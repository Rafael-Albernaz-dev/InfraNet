import { useState } from 'react';
import { FieldValue } from '../../shared/format/field-value';
import { useScreenRead } from '../../shared/hooks/use-screen-read';
import { DataBlock } from '../../shared/ui/DataBlock';
import { KeyValues } from '../../shared/ui/KeyValues';
import { DeviceLink } from '../../shared/ui/ResourceLink';
import { useWorkspace } from '../../shared/workspace-context';
import {
  monitoringSeriesAPI,
  type MonitoringInterfacesData,
} from '../../platform/wails/monitoring';
import { formatMbps } from '../monitoring/monitoring-series-format';
import {
  ConcentratorRead,
  type ConcentratorReaderProps,
} from '../pppoe/pppoe-diag-concentrator-read';
import { PPPReadingAge } from '../pppoe/ppp-reading-age';
import { poolRows } from './concentrator-fields';

export function ConcentratorSummaryTraffic({
  profile,
  activation,
  device,
}: ConcentratorReaderProps) {
  const workspace = useWorkspace();
  const [root, setRoot] = useState<HTMLDivElement | null>(null);
  const [saved, setSaved] = useState<{
    key: string;
    sample?: MonitoringInterfacesData;
  }>();
  const key = JSON.stringify([profile, activation, device.id, device.revision]);
  const sample = saved?.key === key ? saved.sample : undefined;
  const uplink = sample?.interfaces.find((row) => row.is_uplink);
  useScreenRead({
    doc: root?.ownerDocument,
    enabled: Boolean(profile && root),
    scope: key,
    cadence: 2000,
    read: async (current) => {
      const result = await monitoringSeriesAPI
        .interfaces(profile, activation, device.id)
        .catch(() => undefined);
      if (!current()) return;
      if (
        result?.code === 'OK' &&
        result.profile_id === profile &&
        result.activation_id === activation &&
        result.data?.device_id === device.id
      ) {
        setSaved({ key, sample: result.data });
      } else {
        setSaved({ key });
      }
    },
  });
  return (
    <DataBlock
      rootRef={setRoot}
      title="Tráfego ao vivo"
      source="coleta local"
      actions={
        workspace?.openRoute && (
          <DeviceLink
            id={device.id}
            name={device.name}
            tab="Monitoramento"
            subTab="Tráfego"
            as="link"
          >
            Ver no tempo
          </DeviceLink>
        )
      }
      data={{
        state: 'ready',
        content: (
          <KeyValues
            rows={[
              [
                uplink ? `Uplink (${uplink.name})` : 'Uplink',
                uplink?.rx_now_mbps != null || uplink?.tx_now_mbps != null ? (
                  `↓ ${formatMbps(uplink.rx_now_mbps)} · ↑ ${formatMbps(uplink.tx_now_mbps)}`
                ) : (
                  <FieldValue reason="O coletor ainda não tem vazão deste uplink" />
                ),
              ],
              [
                'Clientes PPPoE (soma)',
                <FieldValue reason="A coleta atual não informa a soma da vazão dos clientes" />,
              ],
            ]}
          />
        ),
      }}
    />
  );
}

function PoolUsage({ used, size }: { used?: string; size?: string }) {
  if (!used || !size || Number(size) <= 0)
    return <FieldValue reason="Uso ou tamanho do pool ausente na leitura" />;
  const percent = Math.round((100 * Number(used)) / Number(size));
  if (!Number.isFinite(percent))
    return <FieldValue reason="Uso do pool indisponível" />;
  return (
    <>
      <meter
        min={0}
        max={100}
        high={90}
        value={percent}
        aria-label="Ocupação do pool"
      />{' '}
      <span className={percent >= 90 ? 'st-off' : undefined}>{percent} %</span>{' '}
      <small className="muted">
        {used} de {size}
      </small>
    </>
  );
}

export function ConcentratorSummaryPools(p: ConcentratorReaderProps) {
  const workspace = useWorkspace();
  if (p.blockReason)
    return (
      <DataBlock
        title="Pools"
        source="SSH"
        data={{
          state: 'ready',
          content: <FieldValue reason={p.blockReason} />,
        }}
      />
    );
  return (
    <ConcentratorRead {...p} scope="conc-pools" title="Pools" embedded>
      {(result) => {
        const rows = poolRows(result);
        return (
          <DataBlock
            title="Pools"
            source="SSH"
            age={<PPPReadingAge at={result.ended_at} />}
            note="Quando o pool está cheio, o equipamento deixa de entregar IP a clientes novos."
            actions={
              workspace?.openRoute && (
                <DeviceLink
                  id={p.device.id}
                  name={p.device.name}
                  tab="IP"
                  subTab="Pools"
                  as="link"
                >
                  Ver pools
                </DeviceLink>
              )
            }
            data={{
              state: 'ready',
              content: rows.length ? (
                <KeyValues
                  rows={rows.map((row) => [
                    row.name || 'Pool',
                    <PoolUsage used={row.count} size={row.size} />,
                  ])}
                />
              ) : (
                <FieldValue reason="Nenhum pool IPv4 foi informado nesta leitura" />
              ),
            }}
          />
        );
      }}
    </ConcentratorRead>
  );
}
