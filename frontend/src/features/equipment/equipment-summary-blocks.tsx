import { collectorMetricText } from './collector-metrics';
import { EquipmentStateLabel } from './equipment-state-label';
import { Fragment } from 'react';
import type { ReactNode } from 'react';
import type { Device } from './equipment-api';
import {
  formatEquipmentRole,
  formatMetric,
  formatDate,
  formatRouterDuration,
  exactVolume,
  formatVolumePair,
} from './network-format';
import { formatLastReboot, stamp } from './equipment-reading-format';
import { DataBlock } from '../../shared/ui/DataBlock';
import { readingUpdateState } from './reading-update-state';
import type { ReadingUpdateStatus } from './reading-update-state';
export function Summary({
  device,
  before,
  resources,
  statistics,
  status,
}: {
  device: Device;
  before?: ReactNode;
  resources?: ReactNode;
  statistics?: ReactNode;
  status?: ReadingUpdateStatus;
}) {
  const r = device.result!;
  const pairs: [string, ReactNode][] = [
    ['Nome', device.identity || r.identity || device.name],
    ['IP', device.address],
    ['Tipo', formatEquipmentRole(device.role)],
    ['Grupo', device.group_path || 'Sem grupo'],
    ['Estado', <EquipmentStateLabel device={device} />],
    ['Modelo', r.board],
    ['Versão', r.version],
    ['Ligado há', formatRouterDuration(r.uptime)],
    ['Último reinício', formatLastReboot(device)],
    ['Visto online por último', lastSeen(device)],
    ...(device.note
      ? ([['Observação', device.note]] as [string, ReactNode][])
      : []),
  ];
  return (
    <div className="grid">
      {before}
      <DataBlock
        title="Equipamento"
        source="SSH"
        age={stamp(device)}
        data={readingUpdateState(
          <>
            <dl className="kv">
              {pairs.map(([key, value]) => (
                <Fragment key={key}>
                  <dt>{key}</dt>
                  <dd>{value || 'Não informado nesta leitura'}</dd>
                </Fragment>
              ))}
            </dl>
          </>,
          status,
        )}
      />
      {resources ?? <SavedResources device={device} status={status} />}
      {statistics}
    </div>
  );
}

function SavedResources({
  device,
  status,
}: {
  device: Device;
  status?: ReadingUpdateStatus;
}) {
  const r = device.result!;
  return (
    <DataBlock
      title="Recursos"
      source="SSH"
      age={stamp(device)}
      data={readingUpdateState(
        <dl className="kv">
          <dt>CPU</dt>
          <dd>{formatMetric(r.cpu_percent, '%')}</dd>
          <dt>Memória em uso</dt>
          <dd
            title={`${exactVolume(r.free_memory_bytes)} / ${exactVolume(r.total_memory_bytes)}`}
          >
            {formatVolumePair(
              Math.max(0, r.total_memory_bytes - r.free_memory_bytes),
              r.total_memory_bytes,
            )}
          </dd>
          <dt>Temperatura</dt>
          <dd>{formatMetric(device.monitoring?.temperature, '°C')}</dd>
          <dt>Tensão</dt>
          <dd>{formatMetric(device.monitoring?.voltage, 'V')}</dd>
          <dt>Latência / perda</dt>
          <dd title="Do ping do coletor">{collectorMetricText(device)}</dd>
        </dl>,
        status && { ...status, error: undefined },
      )}
    />
  );
}

function lastSeen(device: Device) {
  if (device.pulse?.state === 'ONLINE' && !device.cpe_login) return 'agora';
  if (device.pulse?.last_reply) return formatDate(device.pulse.last_reply);
  return 'Nunca respondeu';
}
