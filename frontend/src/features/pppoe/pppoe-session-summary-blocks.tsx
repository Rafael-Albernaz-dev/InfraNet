import { useEffect, useState, type ReactNode } from 'react';
import {
  deviceLogAPI,
  type LogRow,
  type PPReadRow,
  type PPRow,
} from '../../platform/wails/presentation';
import type { PPObservation } from '../../platform/wails/pppoe-types';
import { Button } from '../../shared/ui/Button';
import { DeviceLink } from '../../shared/ui/ResourceLink';
import { DataBlock, type DataState } from '../../shared/ui/DataBlock';
import { DataTable } from '../../shared/ui/DataTable';
import { KeyValues } from '../../shared/ui/KeyValues';
import { FieldValue } from '../../shared/format/field-value';
import type { Device } from '../equipment/equipment-api';
import {
  logRowKey,
  logWhenStamp,
  logWhenText,
} from '../equipment/device-log-format';
import { readingAge } from '../equipment/equipment-reading-format';
import {
  exactRate,
  formatDate,
  uptimeTitle,
} from '../equipment/network-format';
import { formatPPUptime } from '../equipment/pppoe-format';
import { formatInstantRate } from './live-rate-cache';
import { OfflineEvidence } from './pppoe-context';
import { appliedSpeed, planDiffers, sessionPlan } from './pppoe-plan';
import { SessionStateBadge } from './ppp-wallet-ui';

const UNKNOWN = 'Não informado nesta leitura';
const NOT_COLLECTED = 'O app ainda não coleta este dado';

type InfoRows = [string, ReactNode][];

function formatDuplication(count: number): ReactNode {
  if (count > 1) return <span className="st-off">{count} sessões</span>;
  if (count === 1) return 'Sem duplicidade';
  return UNKNOWN;
}

function formatServiceVlan(selected: PPRow): string {
  const c = selected.context;
  if (!c || (!c.service && c.vlan === undefined)) return UNKNOWN;
  return `${c.service || '—'} · ${c.vlan ?? '—'}`;
}

function concentratorCell(
  device: Device,
  openEquipment?: (id: string) => void,
): ReactNode {
  if (!openEquipment) return device.name;
  return (
    <DeviceLink
      id={device.id}
      name={device.name}
      device={{
        id: device.id,
        name: device.name,
        address: device.address,
        role: device.role,
        revision: device.revision,
        active: device.active,
        note: device.note,
        inMaintenance: Boolean(device.maintenance),
      }}
      onOpen={openEquipment}
    />
  );
}

function sessionTimingRow(selected: PPRow): [string, ReactNode] {
  const offline = selected.state === 'OFFLINE';
  return [
    offline ? 'Desconectou em' : 'Conectado há',
    <span key="up" title={uptimeTitle(selected.uptime)}>
      {offline
        ? formatDate(selected.absent_end || '')
        : formatPPUptime(selected.uptime)}
    </span>,
  ];
}

export function SessionCoreBlock(p: {
  selected: PPRow;
  current: PPObservation;
  device: Device;
  fastTrack?: number;
  openEquipment?: (id: string) => void;
}) {
  const { selected, current, device, openEquipment } = p;
  const c = selected.context;
  const offline = selected.state === 'OFFLINE';
  const rows: InfoRows = [
    ['Login PPPoE', selected.login || UNKNOWN],
    [
      'Estado',
      <SessionStateBadge
        key="st"
        state={selected.state || 'ONLINE'}
        absentEnd={selected.absent_end}
        blocked={selected.blocked}
      />,
    ],
    sessionTimingRow(selected),
    ...(offline
      ? ([
          ['Duração da última sessão', formatPPUptime(selected.uptime)],
        ] as InfoRows)
      : []),
    ['IP', selected.address || UNKNOWN],
    [
      'Prefixo IPv6 (delegado)',
      <FieldValue
        key="ipv6"
        value={c?.delegated_prefix}
        reason="Sem prefixo IPv6 delegado"
      />,
    ],
    ['Caller ID', selected.caller_id || UNKNOWN],
    ['Interface', c?.interface || UNKNOWN],
    ['Serviço · VLAN', formatServiceVlan(selected)],
    ['Concentrador', concentratorCell(device, openEquipment)],
    ['Autenticação', selected.encoding || UNKNOWN],
    ['Duplicidade', formatDuplication(selected.duplicates)],
  ];
  return (
    <DataBlock
      title="Sessão"
      source={`SSH (${device.name})`}
      age={readingAge(current.provenance.ended_at)}
      data={{
        state: 'ready',
        content: (
          <>
            <KeyValues rows={rows} />
            {offline && <OfflineEvidence row={selected} />}
          </>
        ),
      }}
    />
  );
}

function planLimitCell(selected: PPRow, fastTrack?: number): ReactNode {
  const c = selected.context;
  const associated = c?.association === 'associated';
  const limits = associated ? appliedSpeed(c) : UNKNOWN;
  const title =
    associated && c
      ? `${exactRate(c.download_limit)} download / ${exactRate(c.upload_limit)} upload`
      : undefined;
  return (
    <span className={planDiffers(c) ? 'diverge' : undefined} title={title}>
      {limits}
      {planDiffers(c) && ' · diferente do plano'}
      {fastTrack !== undefined && fastTrack > 0 && (
        <small className="cell-sub">limite lido, não garantido</small>
      )}
    </span>
  );
}

export function SessionPlanBlock(p: {
  selected: PPRow;
  current: PPObservation;
  fastTrack?: number;
}) {
  const { selected, current, fastTrack } = p;
  const c = selected.context;
  const verifiedProfile =
    c?.secret_state === 'active' && c.profile
      ? c.profile
      : selected.catalog_profile || UNKNOWN;
  const rows: InfoRows = [
    ['Cliente', selected.client || UNKNOWN],
    ['Plano (ERP)', sessionPlan(c, selected.catalog_profile)],
    ['Limite aplicado agora', planLimitCell(selected, fastTrack)],
    ['Perfil PPP', verifiedProfile],
    ['Pool', <FieldValue key="pool" reason={NOT_COLLECTED} />],
    [
      'Situação',
      selected.blocked ? (
        <span className="st-off">Bloqueado</span>
      ) : (
        <span className="st-on">Liberado</span>
      ),
    ],
  ];
  return (
    <DataBlock
      title="Plano e cadastro"
      source="SSH"
      age={readingAge(current.provenance.ended_at)}
      data={{
        state: 'ready',
        content: (
          <>
            <KeyValues rows={rows} />
            {!c && current.context_omitted && (
              <p className="muted">
                {selected.catalog_profile
                  ? 'Contexto do túnel não incluído por limite nesta leitura.'
                  : 'Contexto não incluído por limite. VLAN, IPv6 e plano indisponíveis nesta leitura.'}
              </p>
            )}
          </>
        ),
      }}
    />
  );
}

export function SessionConsumptionBlock(p: {
  selected: PPRow;
  sample?: PPReadRow;
  onTraffic: () => void;
}) {
  const offline = p.selected.state === 'OFFLINE';
  const dl = formatInstantRate(p.sample?.download ?? p.selected.download);
  const ul = formatInstantRate(p.sample?.upload ?? p.selected.upload);
  const rows: InfoRows = [
    [
      'Agora',
      offline ? <FieldValue reason="Sessão OFFLINE" /> : `↓ ${dl} · ↑ ${ul}`,
    ],
    ['Nesta sessão', <FieldValue key="sess" reason={NOT_COLLECTED} />],
    ['Hoje', <FieldValue key="today" reason={NOT_COLLECTED} />],
    ['Últimos 30 dias', <FieldValue key="30d" reason={NOT_COLLECTED} />],
    ['Pico 24 h', <FieldValue key="peak" reason={NOT_COLLECTED} />],
  ];
  return (
    <DataBlock
      title="Consumo"
      source="coleta local"
      age={offline ? '—' : 'ao vivo'}
      data={{
        state: 'ready',
        content: (
          <>
            <KeyValues rows={rows} />
            <div className="actions">
              <Button className="link-control" onClick={p.onTraffic}>
                Ver gráfico
              </Button>
            </div>
          </>
        ),
      }}
    />
  );
}

function SessionPPPLogTable({ rows }: { rows: LogRow[] }) {
  return (
    <>
      <DataTable
        tableId="session-ppp-log"
        className="session-ppp-log-table"
        aria-label="Log PPP deste login"
        emptyMessage={() =>
          'Nenhuma linha de log PPP encontrada para este login.'
        }
      >
        <thead>
          <tr>
            <th data-column="when">Quando</th>
            <th data-column="message">Mensagem</th>
          </tr>
        </thead>
        <tbody>
          {rows.map((row, index) => {
            const rowKey = logRowKey(row, index);
            const stamp = logWhenStamp(row);
            const stampMs = stamp ? Date.parse(stamp) : NaN;
            return (
              <tr key={rowKey} data-row-id={rowKey}>
                <td data-number={Number.isFinite(stampMs) ? stampMs : ''}>
                  {stamp ? formatDate(stamp) : logWhenText(row)}
                </td>
                <td className="table-text-long" title={row.message}>
                  {row.message}
                </td>
              </tr>
            );
          })}
        </tbody>
      </DataTable>
      <p className="muted">
        Do log do concentrador, lido a cada 1 min. Sem botão.
      </p>
    </>
  );
}

function sessionLogBlockState(
  current: { rows?: LogRow[]; error?: string } | undefined,
  retry: () => void,
): DataState {
  if (!current) return { state: 'loading' };
  if (current.error) {
    return {
      state: 'failed',
      reason: 'Não foi possível carregar o log PPP deste login.',
      technical: current.error,
      retry,
    };
  }
  return {
    state: 'ready',
    content: <SessionPPPLogTable rows={current.rows || []} />,
  };
}

export function SessionPPPLogBlock(p: {
  profile: string;
  activation: string;
  device: Device;
  login: string;
}) {
  const { profile, activation, device, login } = p;
  const [state, setState] = useState<{
    key: string;
    rows?: LogRow[];
    at?: string;
    error?: string;
  }>();
  const [reload, bump] = useState(0);
  const key = JSON.stringify([profile, device.id, login]);
  useEffect(() => {
    if (!profile || !device.id || !login) return;
    let alive = true;
    void Promise.resolve()
      .then(() =>
        deviceLogAPI.list(profile, activation, {
          device_id: device.id,
          category: 'ppp',
          login,
          period: '7d',
          limit: 100,
        }),
      )
      .then((res) => {
        if (!alive || !res) return;
        if (
          res.code === 'OK' &&
          res.data &&
          res.profile_id === profile &&
          res.activation_id === activation
        ) {
          setState({ key, rows: res.data.rows || [], at: res.data.at });
        } else {
          setState((last) =>
            last?.key === key && last.rows ? last : { key, error: res.code },
          );
        }
      })
      .catch(() => {
        if (alive)
          setState((last) =>
            last?.key === key && last.rows
              ? last
              : { key, error: 'SERVICE_UNAVAILABLE' },
          );
      });
    return () => {
      alive = false;
    };
  }, [profile, activation, device.id, login, key, reload]);
  const current = state?.key === key ? state : undefined;
  return (
    <DataBlock
      title="Log PPP deste login"
      source={`log do ${device.name}`}
      age={readingAge(current?.at)}
      data={sessionLogBlockState(current, () => bump((n) => n + 1))}
    />
  );
}
