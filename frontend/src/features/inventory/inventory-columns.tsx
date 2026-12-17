import { collectorMetric } from '../equipment/collector-metrics';
import './inventory-pulse.css';
import { RadioRoles } from '../equipment/radio-contract';
import { InventoryPulseCell } from './inventory-pulse-cell';
import { equipmentPulseState } from '../equipment/equipment-reading-format';
import type { Device, Credential } from '../equipment/equipment-api';
import { equipmentType } from '../equipment/equipment-layout';
import {
  latestSavedReading,
  liveReading,
  routerDurationSeconds,
} from '../equipment/equipment-reading-format';
import {
  formatDate,
  formatDuration,
  formatMetric,
  uptimeTitle,
} from '../equipment/network-format';

type Context = { device: Device; now: number; credentials: Credential[] };
type Column = {
  id: string;
  label: string;
  cell: (c: Context) => React.ReactNode;
};
export function isDeviceInMaintenance(
  device: Device,
  now = Date.now(),
): boolean {
  const until = device.maintenance?.until;
  if (!until) return false;
  const ts = Date.parse(until);
  return Number.isFinite(ts) && now < ts;
}

export function inventoryNameCell(
  d: Device,
  inMaint: boolean,
  opening: boolean,
) {
  return (
    <td className="inventory-device-name" title={d.name}>
      {d.name}
      {inMaint && (
        <span
          className="tag-manut"
          title={d.maintenance?.reason || 'Em manutenção'}
        >
          Manutenção
        </span>
      )}
      {!d.active && <span className="muted"> (inativo)</span>}
      {opening && <span className="state"> · Abrindo…</span>}
    </td>
  );
}

export function inventoryModelLabel(device: Device) {
  return (
    device.model_label ||
    device.result?.board ||
    device.radio_summary?.model ||
    ''
  );
}

const metric = (v: number | undefined, unit: string) =>
  v === undefined ? '—' : formatMetric(v, unit);
const latest = (d: Device) => {
  const saved = latestSavedReading({ ...d, live: undefined });
  return {
    saved,
    radio:
      saved.at && saved.at === d.radio_summary?.observed_at
        ? d.radio_summary
        : undefined,
    monitoring:
      saved.at && saved.at === d.monitoring_at ? d.monitoring : undefined,
    result:
      saved.at && saved.at === d.result?.observed_at ? d.result : undefined,
  };
};
function memory(d: Device) {
  const { radio, monitoring, result } = latest(d);
  if (radio?.memory !== undefined) return metric(radio.memory, '%');
  const free = monitoring?.free_memory ?? result?.free_memory_bytes;
  const total = monitoring?.total_memory ?? result?.total_memory_bytes;
  return total && free !== undefined && free <= total
    ? metric(((total - free) / total) * 100, '%')
    : '—';
}
function onlineClients(device: Device, now = Date.now()) {
  if (device.role === RadioRoles.ap) return device.radio_summary?.clients;
  return (
    liveReading(device, now)?.clients ??
    device.pppoe?.online ??
    device.radio_summary?.clients
  );
}

function lastOnline({ device, now }: Context) {
  if (equipmentPulseState(device, now) === 'ONLINE' && !device.cpe_login)
    return 'agora';
  const lastReply = device.pulse?.last_reply;
  if (!lastReply) return 'Nunca respondeu';
  const age = now - Date.parse(lastReply);
  return age >= 0 && age < 1000 ? 'agora' : formatDate(lastReply);
}
function uptimeCandidates(device: Device) {
  const { live, radio_summary: radio, result } = device;
  const monitoring = device.monitoring?.uptime;
  return [
    { at: live?.at, seconds: live?.uptime_seconds, exact: undefined },
    {
      at: radio?.observed_at,
      seconds: routerDurationSeconds(radio?.uptime),
      exact: radio?.uptime,
    },
    {
      at: device.monitoring_at,
      seconds: monitoring?.known ? monitoring.min / 1e9 : undefined,
      exact: monitoring?.known ? uptimeTitle(monitoring) : undefined,
    },
    {
      at: result?.observed_at,
      seconds: routerDurationSeconds(result?.uptime),
      exact: result?.uptime,
    },
  ];
}
function latestInventoryUptime(device: Device, now: number) {
  let latest: { at: string; seconds: number; exact?: string } | undefined;
  let latestTime = -Infinity;
  for (const { at, seconds, exact } of uptimeCandidates(device)) {
    if (
      !at ||
      seconds === undefined ||
      !Number.isFinite(seconds) ||
      seconds < 0
    )
      continue;
    const time = Date.parse(at);
    if (!Number.isFinite(time) || time <= latestTime) continue;
    latest = { at, seconds, exact };
    latestTime = time;
  }
  if (!latest) return;
  const elapsed = Math.max(0, now - latestTime) / 1000;
  return { ...latest, seconds: latest.seconds + elapsed };
}

function runningDuration(value: number) {
  if (value > 0 && value < 1) return formatMetric(value * 1000, 'ms');
  const seconds = Math.floor(value);
  const days = Math.floor(seconds / 86400);
  const hours = Math.floor(seconds / 3600) % 24;
  const minutes = Math.floor(seconds / 60) % 60;
  return [
    days && days + ' d',
    (days || hours) && hours + ' h',
    (days || hours || minutes) && minutes + ' min',
    (seconds % 60) + ' s',
  ]
    .filter(Boolean)
    .join(' ');
}
function uptimeCell({ device, now }: Context) {
  const sample = latestInventoryUptime(device, now);
  if (!sample)
    return latestSavedReading(device, now).at ? (
      <span title="Tempo ligado ausente na leitura">—</span>
    ) : (
      '—'
    );
  const duration = runningDuration(sample.seconds);
  const date = formatDate(sample.at);
  return (
    <span
      className="table-text-long"
      title={`${sample.exact || duration} · ${date}`}
    >
      {duration}
    </span>
  );
}
export const columns: Column[] = [
  {
    id: 'config',
    label: 'Configuração',
    cell: ({ device }) =>
      device.config
        ? `${device.config.unchanged ? 'Igual desde' : 'Alterada em'} ${formatDate(device.config.at)}`
        : 'Ainda sem cópia',
  },
  {
    id: 'client_login',
    label: 'Login do cliente',
    cell: ({ device }) => device.cpe_login?.login || '—',
  },
  { id: 'status', label: 'Estado', cell: pulseCell },
  {
    id: 'last_online',
    label: 'Visto online por último',
    cell: lastOnline,
  },
  {
    id: 'last_reboot',
    label: 'Último reinício',
    cell: ({ device }) =>
      device.last_reboot ? formatDate(device.last_reboot) : '—',
  },
  {
    id: 'role',
    label: 'Papel',
    cell: ({ device }) => equipmentType(device.role),
  },
  {
    id: 'group',
    label: 'Grupo',
    cell: ({ device }) => device.group_path || '—',
  },
  {
    id: 'model',
    label: 'Modelo',
    cell: ({ device }) => inventoryModelLabel(device) || '—',
  },
  { id: 'address', label: 'Endereço', cell: ({ device }) => device.address },
  {
    id: 'online',
    label: 'Clientes online',
    cell: ({ device }) => onlineClients(device) ?? '—',
  },
  {
    id: 'offline',
    label: 'Clientes offline',
    cell: ({ device }) => device.pppoe?.offline ?? '—',
  },
  {
    id: 'uptime',
    label: 'Uptime',
    cell: uptimeCell,
  },
  {
    id: 'cpu',
    label: 'CPU',
    cell: ({ device }) => metric(latestSavedReading(device).cpu, '%'),
  },
  {
    id: 'last_reading',
    label: 'Última leitura',
    cell: ({ device }) => {
      const now = Date.now();
      const fault = device.live?.fault;
      if (
        !device.access_failure &&
        (fault === 'refused' || fault === 'key_changed')
      )
        return (
          <span className="st-off">
            {fault === 'refused' ? 'SENHA INCORRETA' : 'CHAVE SSH ALTERADA'}
          </span>
        );
      const at = latestSavedReading(device, now).at;
      return at ? (
        <span title={formatDate(at)}>
          há {formatDuration(Math.max(0, now - Date.parse(at)) / 1000)}
        </span>
      ) : (
        'Ainda sem leitura'
      );
    },
  },
  {
    id: 'latency',
    label: 'Latência',
    cell: ({ device }) => metric(collectorMetric(device, 'latency_ms'), 'ms'),
  },
  {
    id: 'loss',
    label: 'Perda',
    cell: ({ device }) => metric(collectorMetric(device, 'loss_percent'), '%'),
  },
  { id: 'memory', label: 'Memória', cell: ({ device }) => memory(device) },
  {
    id: 'temperature',
    label: 'Temperatura',
    cell: ({ device }) => {
      const d = latest(device);
      return metric(d.radio?.temperature ?? d.monitoring?.temperature, '°C');
    },
  },
  {
    id: 'voltage',
    label: 'Tensão',
    cell: ({ device }) => {
      const d = latest(device);
      return metric(d.radio?.voltage ?? d.monitoring?.voltage, 'V');
    },
  },
  {
    id: 'system',
    label: 'Sistema',
    cell: ({ device }) => latestSavedReading(device).version || '—',
  },
  {
    id: 'credential',
    label: 'Credencial',
    cell: ({ device, credentials }) =>
      credentials.find((c) => c.id === device.credential_id)?.alias || '—',
  },
  {
    id: 'query',
    label: 'Consulta',
    cell: ({ device }) => device.transport?.toUpperCase() || '—',
  },
  {
    id: 'note',
    label: 'Observação',
    cell: ({ device }) => device.note || '—',
  },
];
export const defaultColumns = [
  'equipment',
  'status',
  'last_online',
  'role',
  'group',
  'address',
  'online',
];
export const columnById = (id: string) => columns.find((c) => c.id === id);

function pulseCell({ device, now }: Context) {
  return <InventoryPulseCell device={device} now={now} />;
}

// Values are typed per metric; IPs, versions and names always keep text ordering.
const sortMetrics: Record<string, (c: Context) => number | string> = {
  latency: ({ device }) => collectorMetric(device, 'latency_ms') ?? '',
  loss: ({ device }) => collectorMetric(device, 'loss_percent') ?? '',
  last_online: ({ device }) =>
    device.pulse?.last_reply ? Date.parse(device.pulse.last_reply) : '',
  last_reboot: ({ device }) =>
    device.last_reboot ? Date.parse(device.last_reboot) : '',
  cpu: (c) => latestSavedReading(c.device, c.now).cpu ?? '',
  online: ({ device, now }) => onlineClients(device, now) ?? '',
  offline: ({ device }) => device.pppoe?.offline ?? '',
  uptime: ({ device, now }) =>
    latestInventoryUptime(device, now)?.seconds ?? '',
  temperature: ({ device }) =>
    latest(device).radio?.temperature ??
    latest(device).monitoring?.temperature ??
    '',
  voltage: ({ device }) =>
    latest(device).radio?.voltage ?? latest(device).monitoring?.voltage ?? '',
  memory: ({ device }) => {
    const text = memory(device);
    return text === '—'
      ? ''
      : Number(text.replace('%', '').replace(',', '.').trim());
  },
  last_reading: (c) => {
    const at = latestSavedReading(c.device, c.now).at;
    return at ? Date.parse(at) : '';
  },
};
export function inventorySortValue(
  id: string,
  c: Context,
): number | string | undefined {
  return sortMetrics[id]?.(c);
}
export { equipmentPulseState } from '../equipment/equipment-reading-format';
