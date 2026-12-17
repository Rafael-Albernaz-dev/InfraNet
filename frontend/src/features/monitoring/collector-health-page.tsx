import { useEventsClock } from './event-priority-state';
import { useState } from 'react';
import type {
  CollectorDeviceReadHealth,
  CollectorReadHealth,
} from '../../platform/wails/collector';
import { Button } from '../../shared/ui/Button';
import { DeviceLink } from '../../shared/ui/ResourceLink';
import { DataBlock, type DataState } from '../../shared/ui/DataBlock';
import { DataTable } from '../../shared/ui/DataTable';
import type { TableShowConfig } from '../../shared/ui/table-model';
import { formatAge } from '../equipment/network-format';
import {
  deviceRoleLabel,
  formatDeviceCommonError,
  formatDeviceGaps24h,
  formatDeviceLastRead,
  formatDeviceSuccess24h,
  formatSecondsBR,
} from './collector-health-format';
import { useCollectorHealth } from './use-collector-health';

function collectorHealthShowConfig(onlyProblem?: boolean): TableShowConfig {
  return {
    key: 'saude',
    items: [
      {
        id: 'em_dia',
        label: 'Em dia',
        defaultShown: !onlyProblem,
        matches: (r) => r.props['data-health-status'] === 'ok',
      },
      {
        id: 'so_ping',
        label: 'Só ping',
        defaultShown: !onlyProblem,
        matches: (r) => r.props['data-health-status'] === 'ping_only',
      },
      {
        id: 'com_problema',
        label: 'Com problema',
        defaultShown: true,
        matches: (r) => {
          const s = r.props['data-health-status'];
          return s !== 'ok' && s !== 'ping_only';
        },
      },
    ],
  };
}

const DEFAULT_HEALTH_COLUMNS = [
  'type',
  'status',
  'last_read',
  'success_24h',
  'gaps_24h',
  'common_error',
  'slowest',
];

const DESCRIPTION =
  'Leituras das últimas 24 h feitas pelo coletor. Falha repetida (3 ou mais seguidas, ou 10 em 12 h) ' +
  'vira o evento "Leitura falhando" em Eventos; ela some quando a leitura volta. ' +
  'Equipamento fora do ar não conta como falha de leitura. Senha recusada não é tentada de novo até ' +
  'alguém trocar a credencial. Clique na situação para ver os eventos ou trocar a credencial.';

function StatusCell(p: {
  device: CollectorDeviceReadHealth;
  openEquipment: (id: string) => void;
  openDeviceEvents: (id: string) => void;
}) {
  const { device } = p;
  if (device.status === 'ok') return <span className="st-on">Em dia</span>;
  if (device.status === 'offline')
    return <span className="st-off">Fora do ar</span>;
  if (device.status === 'ping_only')
    return <span className="muted">Só ping</span>;
  if (device.status === 'failing') {
    return (
      <Button
        className="link-control"
        onClick={() => p.openDeviceEvents(device.device_id)}
      >
        <span className="st-aviso">Falha repetida</span>
      </Button>
    );
  }
  return (
    <DeviceLink
      id={device.device_id}
      name={device.name}
      onOpen={p.openEquipment}
    >
      <span className="st-aviso">Sem acesso</span>
    </DeviceLink>
  );
}

function renderHealthRow(
  device: CollectorDeviceReadHealth,
  openEquipment: (id: string) => void,
  openDeviceEvents: (id: string) => void,
) {
  return (
    <tr
      key={device.device_id}
      data-row-id={device.device_id}
      data-health-status={device.status}
    >
      <td data-value={device.name}>
        <DeviceLink
          id={device.device_id}
          name={device.name}
          onOpen={openEquipment}
        />
      </td>
      <td>{deviceRoleLabel(device.role)}</td>
      <td>
        <StatusCell
          device={device}
          openEquipment={openEquipment}
          openDeviceEvents={openDeviceEvents}
        />
      </td>
      <td>{formatDeviceLastRead(device)}</td>
      <td>{formatDeviceSuccess24h(device)}</td>
      <td>{formatDeviceGaps24h(device)}</td>
      <td>{formatDeviceCommonError(device)}</td>
      <td>{formatSecondsBR(device.slowest_ms)}</td>
    </tr>
  );
}

function HealthTable(p: {
  devices: CollectorDeviceReadHealth[];
  onlyProblem?: boolean;
  openEquipment: (id: string) => void;
  openDeviceEvents: (id: string) => void;
}) {
  return (
    <>
      <DataTable
        tableId="saude"
        initialPageSize={25}
        aria-label="Saúde da coleta"
        defaultColumns={DEFAULT_HEALTH_COLUMNS}
        showConfig={collectorHealthShowConfig(p.onlyProblem)}
        emptyMessage={() => 'Nenhum equipamento com problema de leitura'}
      >
        <thead>
          <tr>
            <th
              title="Equipamento ativo da empresa. Abra a ficha pelo nome."
              data-column="name"
              data-fixed="true"
            >
              Equipamento
            </th>
            <th title="Função do equipamento na rede." data-column="type">
              Tipo
            </th>
            <th
              title="Situação atual do ping, do acesso e das leituras."
              data-column="status"
            >
              Situação
            </th>
            <th
              title="Última leitura bem-sucedida. Fora do ar, mostra a última resposta ao ping."
              data-column="last_read"
            >
              Última leitura
            </th>
            <th
              title="Leituras com sucesso sobre as previstas. Em Só ping, respostas sobre as sondas registradas."
              data-column="success_24h"
            >
              Sucesso 24 h
            </th>
            <th
              title="Intervalos previstos sem amostra de leitura ou, em Só ping, de ping. Tentativas com erro não são lacunas."
              data-column="gaps_24h"
            >
              Lacunas 24 h
            </th>
            <th
              title="Falha mais frequente em 24 h ou no evento de falha repetida em 12 h."
              data-column="common_error"
            >
              Erro mais comum
            </th>
            <th
              title="Maior duração de uma tentativa de leitura em 24 h."
              data-column="slowest"
            >
              Leitura mais lenta
            </th>
          </tr>
        </thead>
        <tbody>
          {p.devices.map((device) =>
            renderHealthRow(device, p.openEquipment, p.openDeviceEvents),
          )}
        </tbody>
      </DataTable>
    </>
  );
}

function buildHealthBlockState(p: {
  health: CollectorReadHealth | null;
  loading: boolean;
  error: string;
  onlyProblem?: boolean;
  openEquipment: (id: string) => void;
  openDeviceEvents: (id: string) => void;
  retry: () => void;
}): DataState {
  if (p.health) {
    return {
      state: 'ready',
      content: (
        <HealthTable
          devices={p.health.devices}
          onlyProblem={p.onlyProblem}
          openEquipment={p.openEquipment}
          openDeviceEvents={p.openDeviceEvents}
        />
      ),
    };
  }
  if (p.loading) return { state: 'loading' };
  return {
    state: 'failed',
    reason: 'Não foi possível ler a saúde da coleta agora.',
    technical: p.error || 'SERVICE_UNAVAILABLE',
    retry: p.retry,
  };
}

export function CollectorHealthPage(p: {
  onBack?: () => void;
  openEquipment: (id: string) => void;
  openDeviceEvents: (id: string) => void;
  initial?: CollectorReadHealth;
  initialOnlyProblem?: boolean;
  embedded?: boolean;
}) {
  const [container, setContainer] = useState<HTMLDivElement | null>(null);
  const { health, loading, error, retry, readStatus } = useCollectorHealth(
    true,
    container,
    p.initial,
  );
  useEventsClock(Boolean(health && !p.initial));
  const age = health?.measured_at ? formatAge(health.measured_at) : '';
  const blockState = buildHealthBlockState({
    health,
    loading,
    error,
    onlyProblem: p.initialOnlyProblem,
    openEquipment: p.openEquipment,
    openDeviceEvents: p.openDeviceEvents,
    retry,
  });
  return (
    <div ref={setContainer}>
      {!p.embedded && (
        <div className="head">
          <h1 className="grow">Saúde da coleta</h1>
          <span className="ch-vivo on">
            <i />
            Atualiza sozinha a cada 10 s
          </span>
          {p.onBack && (
            <Button onClick={p.onBack}>Voltar às Configurações</Button>
          )}
        </div>
      )}
      <DataBlock
        title="Por equipamento"
        note={DESCRIPTION}
        source="coletor"
        age={age}
        readStatus={readStatus}
        data={blockState}
      />
    </div>
  );
}
