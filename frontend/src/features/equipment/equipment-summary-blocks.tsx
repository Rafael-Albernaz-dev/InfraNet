import { collectorMetricText } from './collector-metrics';
import { EquipmentStateLabel } from './equipment-state-label';
import type { ReactNode } from 'react';
import type { Device } from './equipment-api';
import {
  formatMetric,
  formatDate,
  formatRouterDuration,
  exactVolume,
  formatVolumePair,
} from './network-format';
import { formatLastReboot, stamp } from './equipment-reading-format';
import { DataBlock } from '../../shared/ui/DataBlock';
import { KeyValues } from '../../shared/ui/KeyValues';
import { readingUpdateState } from './reading-update-state';
import type { ReadingUpdateStatus } from './reading-update-state';
import { EquipmentIdentityValue } from './equipment-summary-common';
import { equipmentType } from './equipment-layout';
export function Summary({
  device,
  before,
  resources,
  traffic,
  statistics,
  status,
}: {
  device: Device;
  before?: ReactNode;
  resources?: ReactNode;
  traffic?: ReactNode;
  statistics?: ReactNode;
  status?: ReadingUpdateStatus;
}) {
  const r = device.result!;
  const pairs: [string, ReactNode][] = [
    [
      'Nome',
      <EquipmentIdentityValue
        device={device}
        identity={device.identity || r.identity}
      />,
    ],
    ['IP', device.address],
    ['Tipo', equipmentType(device.role)],
    ['Modelo', r.board],
    ['Versão', r.version],
    ['Estado', <EquipmentStateLabel device={device} />],
    ['Ligado há', formatRouterDuration(r.uptime)],
    ['Último reinício', formatLastReboot(device)],
    ['Visto online por último', lastSeen(device)],
    ['Grupo', device.group_path || 'Sem grupo'],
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
          <KeyValues
            rows={pairs.map(([key, value]) => [
              key,
              value || 'Não informado nesta leitura',
            ])}
          />,
          status,
        )}
      />
      {resources ?? <SavedResources device={device} status={status} />}
      {traffic}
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
