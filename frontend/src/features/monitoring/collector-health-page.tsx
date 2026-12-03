import { useMemo, useState } from 'react';
import type {
  CollectorDeviceReadHealth,
  CollectorReadHealth,
} from '../../platform/wails/collector';
import { Button } from '../../shared/ui/Button';
import { DataBlock, type DataState } from '../../shared/ui/DataBlock';
import { DataTable } from '../../shared/ui/DataTable';
import { formatAge } from '../equipment/network-format';
import {
  deviceRoleLabel,
  formatDeviceCommonError,
  formatDeviceGaps24h,
  formatDeviceLastRead,
  formatDeviceSuccess24h,
  formatSecondsBR,
  isProblemDevice,
} from './collector-health-format';
import { useCollectorHealth } from './use-collector-health';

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
    <Button
      className="link-control"
      onClick={() => p.openEquipment(device.device_id)}
    >
      <span className="st-aviso">Sem acesso</span>
    </Button>
  );
}

function renderHealthRow(
  device: CollectorDeviceReadHealth,
  openEquipment: (id: string) => void,
  openDeviceEvents: (id: string) => void,
) {
  return (
    <tr key={device.device_id} data-row-id={device.device_id}>
      <td data-value={device.name}>
        <Button
          className="link-control"
          onClick={() => openEquipment(device.device_id)}
        >
          {device.name}
        </Button>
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
  onlyProblem: boolean;
  onToggleProblem: (checked: boolean) => void;
  openEquipment: (id: string) => void;
  openDeviceEvents: (id: string) => void;
}) {
  const visible = useMemo(
    () => (p.onlyProblem ? p.devices.filter(isProblemDevice) : p.devices),
    [p.devices, p.onlyProblem],
  );
  return (
    <>
      <p className="muted">{DESCRIPTION}</p>
      <label className="collector-health-filter">
        <input
          type="checkbox"
          checked={p.onlyProblem}
          onChange={(e) => p.onToggleProblem(e.target.checked)}
        />{' '}
        Só com problema
      </label>
      <DataTable
        tableId="saude"
        aria-label="Saúde da coleta"
        defaultColumns={DEFAULT_HEALTH_COLUMNS}
        emptyMessage={() => 'Nenhum equipamento com problema de leitura'}
      >
        <thead>
          <tr>
            <th data-column="name" data-fixed="true">
              Equipamento
            </th>
            <th data-column="type">Tipo</th>
            <th data-column="status">Situação</th>
            <th data-column="last_read">Última leitura</th>
            <th data-column="success_24h">Sucesso 24 h</th>
            <th data-column="gaps_24h">Lacunas 24 h</th>
            <th data-column="common_error">Erro mais comum</th>
            <th data-column="slowest">Leitura mais lenta</th>
          </tr>
        </thead>
        <tbody>
          {visible.map((device) =>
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
  onlyProblem: boolean;
  onToggleProblem: (checked: boolean) => void;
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
          onToggleProblem={p.onToggleProblem}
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
  const [onlyProblem, setOnlyProblem] = useState(Boolean(p.initialOnlyProblem));
  const [container, setContainer] = useState<HTMLDivElement | null>(null);
  const { health, loading, error, retry, readStatus } = useCollectorHealth(
    true,
    container,
    p.initial,
  );
  const age = health?.measured_at ? formatAge(health.measured_at) : '';
  const blockState = buildHealthBlockState({
    health,
    loading,
    error,
    onlyProblem,
    onToggleProblem: setOnlyProblem,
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
        source="coletor"
        age={age}
        readStatus={readStatus}
        data={blockState}
      />
    </div>
  );
}
