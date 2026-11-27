import { cloneElement, useCallback, useEffect, useState } from 'react';
import type { PPReadResult } from '../../platform/wails/pppoe-types';
import {
  formatInstantRate,
  mergeLiveRates,
  type RateCache,
} from './live-rate-cache';
import type { Device } from '../equipment/equipment-api';
import { usePPReadState } from './pppoe-read-state';
import {
  useSessionTable,
  SESSION_DEFAULT_COLUMNS,
  type SessionTableControl,
} from './session-table-control';
import { SessionPlanSummary } from './pppoe-plan-cell';
import type { PPRow } from '../../platform/wails/presentation';
import {
  exactRate,
  formatDate,
  uptimeTitle,
} from '../equipment/network-format';
import { runPPExport } from './pppoe-export';
import { formatPPUptime } from '../equipment/pppoe-format';
import type { PPObservation } from '../../platform/wails/pppoe-types';
import { SessionCPE } from './session-cpe';
import { PPPCSVConfirmDialog } from './ppp-csv-confirm';
import { SessionStateBadge } from './ppp-wallet-ui';
import { Button } from '../../shared/ui/Button';
import {
  sessionRoute,
  useWorkspace,
  type WorkspaceActions,
} from '../../shared/workspace-context';
import { DataTable } from '../../shared/ui/DataTable';
export function PPPoEObsActions(p: {
  profile: string;
  activation: string;
  deviceId: string;
  current: PPObservation;
  blocked?: number;
  tab: string;
  base: string;
  disabled: boolean;
  busy: boolean;
  setBusy: (b: boolean) => void;
  setNotice: (s: string) => void;
  setError: (s: string) => void;
  lifeRef: React.MutableRefObject<{ generation: number }>;
  exportFocusRef: React.MutableRefObject<'sanitized' | 'operational' | ''>;
  exportControlRef: React.RefObject<HTMLButtonElement | null>;
  csvExportControlRef: React.RefObject<HTMLButtonElement | null>;
}) {
  const { current, busy, exportControlRef, csvExportControlRef } = p;
  const [confirmCsv, setConfirmCsv] = useState(false);
  const onExport = (kind: 'sanitized' | 'operational') =>
    runPPExport(kind, {
      profile: p.profile,
      activation: p.activation,
      deviceId: p.deviceId,
      observationId: current.observation_id,
      base: p.base,
      tab: p.tab,
      setBusy: p.setBusy,
      setNotice: p.setNotice,
      setError: p.setError,
      lifeRef: p.lifeRef,
      exportFocusRef: p.exportFocusRef,
    });
  const offline = current.offline || 0;
  const online = current.online || Math.max(0, current.count - offline);
  const blocked = p.blocked || 0;
  return (
    <>
      <div className="bar">
        <b>
          <span className="st-on">{online} ONLINE</span>
          {blocked > 0 && ` (${blocked} bloqueados)`} ·{' '}
          <span className="st-off">{offline} OFFLINE</span>
        </b>
        <span className="ch-vivo on">
          <i />
          Ao vivo
        </span>
        <span className="grow" />
        <Button
          type="submit"
          ref={csvExportControlRef}
          disabled={busy}
          onClick={() => setConfirmCsv(true)}
          aria-label="Exportar CSV operacional"
        >
          Exportar CSV
        </Button>
        <Button
          type="submit"
          ref={exportControlRef}
          disabled={busy}
          onClick={() => onExport('sanitized')}
        >
          Exportar JSON sanitizado
        </Button>
      </div>
      {current.context_omitted && (
        <p role="status">
          Contexto não incluído por limite. As sessões e seus estados foram
          preservados.
        </p>
      )}
      <PPPCSVConfirmDialog
        open={confirmCsv}
        onClose={() => setConfirmCsv(false)}
        onConfirm={() => {
          setConfirmCsv(false);
          onExport('operational');
        }}
      />
    </>
  );
}
function SessionPlanCell({
  row,
  fastTrack,
}: {
  row: PPRow;
  fastTrack?: number;
}) {
  const dl = row.context?.download_limit,
    ul = row.context?.upload_limit;
  return (
    <td title={`${exactRate(dl)} download / ${exactRate(ul)} upload`}>
      <SessionPlanSummary row={row} fastTrack={fastTrack} />
    </td>
  );
}
type SessionsTableProps = {
  rows: PPRow[];
  device?: Device;
  blocked?: boolean;
  control?: SessionTableControl;
  fastTrack?: number;
  contextOmitted?: boolean;
  profile?: string;
  activation?: string;
  deviceId?: string;
  observation?: string;
  openEquipment?: (id: string) => void;
  onDetail: (row: PPRow, trigger: HTMLElement) => void;
};
function SessionLoginTrigger({
  row,
  opening,
  onOpen,
}: {
  row: PPRow;
  opening?: boolean;
  onOpen: (row: PPRow, trigger: HTMLElement) => void;
}) {
  return (
    <td>
      <Button
        className="row-trigger"
        aria-label={'Detalhar ' + row.login + ' ' + row.remote_id}
        onClick={(e) => {
          e.stopPropagation();
          onOpen(row, e.currentTarget);
        }}
      >
        {row.login || 'Não informado nesta leitura'}
      </Button>
      {opening && <span className="state"> Abrindo…</span>}
    </td>
  );
}
function renderPPPoESessionRow(
  p: Omit<SessionsTableProps, 'rows'> & {
    row: PPRow;
    opening?: boolean;
    ws?: WorkspaceActions;
    onOpenRow?: (row: PPRow, trigger: HTMLElement) => void;
  },
) {
  const { row, opening, ws } = p;
  const open = p.onOpenRow || p.onDetail;
  const offline = row.state === 'OFFLINE';
  return (
    <tr
      className={opening ? 'click opening' : 'click'}
      data-row-id={row.row_id}
      tabIndex={0}
      onClick={(e) => {
        if ((e.target as HTMLElement).closest('button, a, input, select'))
          return;
        if ((e.ctrlKey || e.metaKey) && ws && row.login) {
          ws.openInNewTab(
            sessionRoute(row.login, p.deviceId, p.observation),
            row.login,
          );
          return;
        }
        open(row, e.currentTarget);
      }}
      onContextMenu={(e) => {
        if (!row.login || !ws) return;
        e.preventDefault();
        ws.openSessionContextMenu(
          {
            login: row.login,
            ip: row.address || '',
            concentratorId: p.deviceId || '',
            observationId: p.observation || '',
            rowId: row.row_id,
            cpeId: row.linked_device_name || undefined,
            online: !offline,
          },
          e.clientX,
          e.clientY,
        );
      }}
    >
      <SessionLoginTrigger row={row} opening={opening} onOpen={open} />
      <td>{row.client || '—'}</td>
      <td>{row.address || 'Não informado nesta leitura'}</td>
      {SessionPlanCell({ row, fastTrack: p.fastTrack })}
      <td>{offline ? '—' : formatInstantRate(row.download)}</td>
      <td>{offline ? '—' : formatInstantRate(row.upload)}</td>
      <td title={uptimeTitle(row.uptime)}>
        {offline ? '—' : formatPPUptime(row.uptime, true)}
      </td>
      <td>
        <SessionStateBadge
          state={row.state || 'ONLINE'}
          absentEnd={row.absent_end}
          blocked={row.blocked}
        />
      </td>
      <td>
        <SessionCPE
          profile={p.profile || ''}
          activation={p.activation || ''}
          deviceId={p.deviceId || ''}
          observation={p.observation || ''}
          row={row.row_id}
          open={p.openEquipment}
        />
      </td>
      <td>{row.mtu ?? 'Não informado nesta leitura'}</td>
      {optionalSessionCells(row)}
    </tr>
  );
}
export function PPPoESessionsTable(p: SessionsTableProps) {
  if (p.device && p.observation)
    return <LiveSessionsTable key={p.device.id} {...p} device={p.device} />;
  return <SessionsTable {...p} />;
}
export type PageSample = {
  key: string;
  result?: PPReadResult;
  age: number;
  error: string;
};
export function SessionPageSampler(
  p: SessionsTableProps & {
    device: Device;
    sampleKey: string;
    publish: (sample: PageSample) => void;
  },
) {
  const { setRoot, result, sampleAge, error } = usePPReadState({
    profile: p.profile || '',
    activation: p.activation || '',
    device: p.device,
    observation: p.observation || '',
    rows: p.rows.filter((r) => r.state !== 'OFFLINE').map((r) => r.row_id),
    automaticLive: true,
    blocked: p.blocked,
  });
  const { publish, sampleKey } = p;
  useEffect(
    () => publish({ key: sampleKey, result, age: sampleAge, error }),
    [publish, sampleKey, result, sampleAge, error],
  );
  return <span hidden ref={setRoot} />;
}
function LiveSessionsTable(p: SessionsTableProps & { device: Device }) {
  const [sample, setSample] = useState<PageSample>();
  const [lastRates, setLastRates] = useState<RateCache>({});
  const publish = useCallback((next: PageSample) => {
    setSample(next);
    if (!next.error && next.result?.rows?.length) {
      setLastRates((old) => mergeLiveRates(old, next.result!.rows));
    }
  }, []);
  const key = p.observation + '|' + p.rows.map((r) => r.row_id).join(',');
  const samples = new Map(sample?.result?.rows.map((r) => [r.row_id, r]));
  const rows = p.rows.map((r) => {
    if (r.state === 'OFFLINE') return r;
    const v = samples.get(r.row_id);
    if (v && sample && !sample.error)
      return { ...r, download: v.download, upload: v.upload };
    const cached = lastRates[r.row_id];
    return cached
      ? { ...r, download: cached.download, upload: cached.upload }
      : r;
  });
  return (
    <>
      <SessionPageSampler {...p} sampleKey={key} publish={publish} />
      <SessionsTable {...p} rows={rows} />
      {sample?.error && <p role="status">{sample.error}</p>}
    </>
  );
}
function SessionsTable(p: SessionsTableProps) {
  const table = useSessionTable(p.control);
  const ws = useWorkspace();
  const [openingId, setOpeningId] = useState('');
  const openRow = (row: PPRow, trigger: HTMLElement) => {
    setOpeningId(row.row_id);
    p.onDetail(row, trigger);
  };
  return (
    <div
      className="table-region"
      tabIndex={0}
      aria-label="Tabela de sessões PPPoE"
    >
      <DataTable
        tableId="sessions"
        aria-label="Sessões PPPoE"
        preference={table.preference}
        service={table.service}
        filters={table.filters}
        defaultColumns={SESSION_DEFAULT_COLUMNS}
      >
        <thead>
          <tr>
            {[
              ['login', 'Login PPPoE'],
              ['client', 'Cliente'],
              ['address', 'IP'],
              ['plan', 'Plano'],
              ['download', 'Download'],
              ['upload', 'Upload'],
              ['uptime', 'Conectado há'],
              ['state', 'Estado'],
              ['linked_device', 'CPE'],
              ['mtu', 'MTU real'],
              ['linked_ap', 'AP'],
              ['absent_end', 'Desconectou em'],
              ['caller_id', 'Caller ID'],
              ['vlan', 'VLAN'],
              ['service', 'Serviço'],
              ['interface', 'Interface'],
              ['session_id', 'Session ID'],
              ['duplicates', 'Duplicidade'],
            ].map(([id, label]) => (
              <th key={id} data-column={id}>
                {label}
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {p.rows.map((row) =>
            cloneElement(
              renderPPPoESessionRow({
                ...p,
                row,
                ws,
                opening: openingId === row.row_id,
                onOpenRow: openRow,
              }),
              {
                key: row.row_id,
              },
            ),
          )}
        </tbody>
      </DataTable>
    </div>
  );
}
function optionalSessionCells(row: PPRow) {
  return (
    <>
      <td>{row.linked_ap_name || '—'}</td>
      <td>{row.absent_end ? formatDate(row.absent_end) : '—'}</td>
      <td>{row.caller_id || '—'}</td>
      <td>{row.context?.vlan ?? '—'}</td>
      <td>{row.context?.service || '—'}</td>
      <td>{row.context?.interface || '—'}</td>
      <td>{row.session_id || '—'}</td>
      <td>{row.duplicates > 1 ? 'Com' : 'Sem'}</td>
    </>
  );
}
