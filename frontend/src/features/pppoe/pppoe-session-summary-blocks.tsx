import { useEffect, useState, type ReactNode } from 'react';
import {
  deviceLogAPI,
  pppoeAPI,
  type LogRow,
  type PPReadRow,
  type PPRow,
  type PPSessionHistory,
} from '../../platform/wails/presentation';
import type { PPObservation } from '../../platform/wails/pppoe-types';
import { Button } from '../../shared/ui/Button';
import { DataBlock, type DataState } from '../../shared/ui/DataBlock';
import { DataTable } from '../../shared/ui/DataTable';
import { KeyValues } from '../../shared/ui/KeyValues';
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
  formatRate,
  uptimeTitle,
} from '../equipment/network-format';
import { formatPPUptime } from '../equipment/pppoe-format';
import { formatInstantRate } from './live-rate-cache';
import { OfflineEvidence, SessionContext } from './pppoe-context';
import { planDiffers, sessionPlan } from './pppoe-plan';
import { SessionStateBadge } from './ppp-wallet-ui';
import { SessionPing } from './session-ping';

const UNKNOWN = 'Não informado nesta leitura';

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
    <Button className="link-control" onClick={() => openEquipment(device.id)}>
      {device.name}
    </Button>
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
      c?.delegated_prefix || <span title="Sem prefixo IPv6 delegado">—</span>,
    ],
    ['Caller ID', selected.caller_id || UNKNOWN],
    ['Interface', c?.interface || UNKNOWN],
    ['Serviço · VLAN', formatServiceVlan(selected)],
    ['Concentrador', concentratorCell(device, openEquipment)],
    [
      'Autenticação',
      <details key="auth">
        <summary>{selected.encoding || UNKNOWN} · Mais informações</summary>
        <SessionContext
          row={selected}
          omitted={current.context_omitted}
          fastTrack={p.fastTrack}
        />
        {offline && <OfflineEvidence row={selected} />}
      </details>,
    ],
    ['Duplicidade', formatDuplication(selected.duplicates)],
    ['MTU', selected.mtu ?? UNKNOWN],
    ['Session ID', selected.session_id || UNKNOWN],
    ['ID no roteador', selected.remote_id || UNKNOWN],
  ];
  return (
    <DataBlock
      title="Sessão"
      source={`SSH (${device.name})`}
      age={readingAge(current.provenance.ended_at)}
      data={{ state: 'ready', content: <KeyValues rows={rows} /> }}
    />
  );
}

function planLimitCell(selected: PPRow, fastTrack?: number): ReactNode {
  const c = selected.context;
  const associated = c?.association === 'associated';
  const limits =
    associated && c?.download_limit && c.upload_limit
      ? `${formatRate(c.download_limit)} / ${formatRate(c.upload_limit)}`
      : UNKNOWN;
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
  const associated = c?.association === 'associated';
  const verifiedProfile =
    associated && c?.secret_state === 'active' ? c.profile || UNKNOWN : UNKNOWN;
  const rows: InfoRows = [
    ['Cliente', selected.client || UNKNOWN],
    ['Plano (ERP)', associated ? sessionPlan(c) : UNKNOWN],
    ['Velocidade aplicada agora', planLimitCell(selected, fastTrack)],
    ['Perfil PPP', verifiedProfile],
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
      data={{ state: 'ready', content: <KeyValues rows={rows} /> }}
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
      offline ? <span title="Sessão OFFLINE">—</span> : `↓ ${dl} · ↑ ${ul}`,
    ],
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

function summarizeDrops(rows: PPSessionHistory[]) {
  const now = Date.now();
  const dayMs = 24 * 60 * 60 * 1000;
  const drops = rows.filter(
    (r) => r.kind !== 'gap' && Boolean(r.disconnected_at),
  );
  const drops24h = drops.filter((r) => {
    const t = Date.parse(r.disconnected_at);
    return Number.isFinite(t) && now - t <= dayMs;
  }).length;
  return { drops24h, drops7d: drops.length, latest: drops[0] };
}

function latestDropCell(
  loaded: PPSessionHistory[] | undefined,
  latest: PPSessionHistory | undefined,
): ReactNode {
  if (!loaded) return 'Carregando…';
  if (!latest) return <span title="Nenhuma queda nos últimos 7 dias">—</span>;
  return `${formatDate(latest.disconnected_at)} · ${latest.reason || UNKNOWN}`;
}

export function SessionQualityBlock(p: {
  profile: string;
  activation: string;
  device: Device;
  observation: string;
  selected: PPRow;
  disabled: boolean;
  onHistory: () => void;
  beforePing?: () => Promise<void>;
  afterPing?: () => void;
}) {
  const { profile, activation, device, selected } = p;
  const [historyState, setHistoryState] = useState<{
    key: string;
    rows?: PPSessionHistory[];
  }>();
  const key = `${profile}|${activation}|${device.id}|${selected.login}`;
  useEffect(() => {
    let alive = true;
    void Promise.resolve()
      .then(() =>
        pppoeAPI.history(
          profile,
          activation,
          device.id,
          selected.login,
          '',
          7,
          '',
        ),
      )
      .then((res) => {
        if (!alive || !res) return;
        if (
          res.code === 'OK' &&
          res.profile_id === profile &&
          res.activation_id === activation
        ) {
          setHistoryState({ key, rows: res.data?.history || [] });
        }
      })
      .catch(() => {
        // Keep quality block usable even if history fetch fails.
      });
    return () => {
      alive = false;
    };
  }, [profile, activation, device.id, selected.login, key]);
  const loaded = historyState?.key === key ? historyState.rows : undefined;
  const summary = loaded ? summarizeDrops(loaded) : undefined;
  const isOffline = selected.state === 'OFFLINE';
  const rows: InfoRows = [
    [
      'Quedas 24 h · 7 dias',
      summary ? `${summary.drops24h} · ${summary.drops7d}` : 'Carregando…',
    ],
    ['Última queda', latestDropCell(loaded, summary?.latest)],
  ];
  return (
    <DataBlock
      title="Qualidade"
      source="coleta local"
      data={{
        state: 'ready',
        content: (
          <>
            <KeyValues rows={rows} />
            <div className="actions">
              <Button className="link-control" onClick={p.onHistory}>
                Ver histórico
              </Button>
              <SessionPing
                key={p.observation + '|' + selected.row_id}
                profile={profile}
                activation={activation}
                device={device}
                address={selected.address}
                beforeOpen={p.beforePing}
                afterClose={p.afterPing}
                observation={p.observation}
                row={selected.row_id}
                blocked={p.disabled || isOffline}
                offline={isOffline}
              />
            </div>
            {isOffline && <p className="muted">Sem leitura: sessão OFFLINE</p>}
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
                  {logWhenText(row)}
                </td>
                <td>
                  <span className="mono">{row.message}</span>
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
    error?: string;
  }>();
  const [reload, bump] = useState(0);
  const key = `${profile}|${activation}|${device.id}|${login}|${reload}`;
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
          setState({ key, rows: res.data.rows || [] });
        } else {
          setState({ key, error: res.code });
        }
      })
      .catch(() => {
        if (alive) setState({ key, error: 'SERVICE_UNAVAILABLE' });
      });
    return () => {
      alive = false;
    };
  }, [profile, activation, device.id, login, key]);
  const current = state?.key === key ? state : undefined;
  return (
    <DataBlock
      title="Log PPP deste login"
      source={`log do ${device.name}`}
      data={sessionLogBlockState(current, () => bump((n) => n + 1))}
    />
  );
}
