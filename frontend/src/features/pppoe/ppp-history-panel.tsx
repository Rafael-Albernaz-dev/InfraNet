import { useOpeningRow } from './use-opening-row';
import { useWorkspace } from '../../shared/workspace-context';
import { cloneElement, useContext, useState } from 'react';
import type { PPSessionHistory } from '../../platform/wails/presentation';
import { Button } from '../../shared/ui/Button';
import { DeviceLink } from '../../shared/ui/ResourceLink';
import { DataBlock, type DataState } from '../../shared/ui/DataBlock';
import { DataTable } from '../../shared/ui/DataTable';
import type { TableShowConfig } from '../../shared/ui/table-model';
import { useTablePreference } from '../../shared/ui/table-preferences';
import type { Device } from '../equipment/equipment-api';
import { readingAge } from '../equipment/equipment-reading-format';
import { SessionRoute } from '../equipment/session-navigation';
import {
  filterAndSortHistoryRows,
  HISTORY_ABSENT,
  HISTORY_PERIODS,
  historyCellValue,
  historyColumns,
  historyFilters,
  type HistoryData,
  type HistoryPeriod,
  useHistoryData,
} from './ppp-history-data';

export type { HistoryPeriod };

export type PPPHistoryPanelProps = {
  profile: string;
  activation: string;
  device?: string;
  devices?: Device[];
  active?: boolean;
  refresh?: number;
  period?: HistoryPeriod;
  onPeriodChange?: (period: HistoryPeriod) => void;
  openEquipment?: (id: string) => void;
};

const HISTORY_FOOTER_BASE =
  'Só quedas: a sessão que ainda está aberta não entra. "Ficou fora" vai da ' +
  'queda até a volta do mesmo login no mesmo concentrador; sem volta, "Ainda ' +
  'fora". Motivo lido do log do concentrador. Mantidas por 1 ano.';

function renderHistoryCell(p: {
  row: PPSessionHistory;
  colId: string;
  index: number;
  clickable: boolean;
  opening: boolean;
  val: string;
  onOpen: (r: PPSessionHistory) => void;
  onOpenEquipment?: (id: string) => void;
}) {
  if (p.index === 0 && p.clickable) {
    return (
      <td key={p.colId} data-value={p.row.disconnected_at || ''}>
        <Button
          className="row-trigger"
          onClick={(ev) => {
            ev.stopPropagation();
            p.onOpen(p.row);
          }}
        >
          {p.val}
        </Button>
        {p.opening && <span className="state"> Abrindo…</span>}
      </td>
    );
  }
  if (p.colId === 'concentrator' && p.onOpenEquipment && p.row.device_id) {
    return (
      <td key={p.colId} data-value={p.val}>
        <DeviceLink
          id={p.row.device_id}
          name={p.val}
          onOpen={p.onOpenEquipment}
        />
      </td>
    );
  }
  const stillOut =
    p.colId === 'outage' &&
    p.row.still_out &&
    p.row.outage_seconds === undefined;
  return (
    <td key={p.colId} data-value={p.val}>
      {stillOut ? <span className="st-off">{p.val}</span> : p.val}
    </td>
  );
}

function rowClass(clickable: boolean, opening: boolean) {
  if (!clickable) return undefined;
  return opening ? 'click opening' : 'click';
}

const PPP_HISTORY_SHOW_CONFIG: TableShowConfig = {
  key: 'ppp-quedas',
  items: [
    {
      id: 'pedido_cliente',
      label: 'Saída pedida pelo cliente',
      defaultShown: true,
      matches: (r) => r.props['data-reason-request'] === 'true',
    },
    {
      id: 'quedas_curtas',
      label: 'Quedas curtas (menos de 1 min)',
      defaultShown: true,
      matches: (r) => r.props['data-short-drop'] === 'true',
    },
    {
      id: 'ainda_fora',
      label: 'Ainda fora',
      defaultShown: true,
      matches: (r) => r.props['data-still-out'] === 'true',
    },
  ],
};

function renderHistoryRow({
  ws,
  row,
  cols,
  deviceNames,
  opening,
  onOpen,
  onOpenEquipment,
}: {
  ws: ReturnType<typeof useWorkspace>;
  row: PPSessionHistory;
  cols: { id: string }[];
  deviceNames: Map<string, string>;
  opening: boolean;
  onOpen: (r: PPSessionHistory) => void;
  onOpenEquipment?: (id: string) => void;
}) {
  const login = row.row?.login || row.login;
  const clickable = Boolean(login);
  const isClientRequest =
    (row.reason || '').trim().toLowerCase() === 'pedido do cliente';
  const isShortDrop =
    row.outage_seconds !== undefined && row.outage_seconds < 60;
  const isStillOut = Boolean(row.still_out && row.outage_seconds === undefined);
  return (
    <tr
      data-row-id={String(row.id)}
      tabIndex={clickable ? 0 : undefined}
      onContextMenu={
        clickable
          ? (ev) =>
              ws?.openSessionContextMenu(
                {
                  login,
                  ip: row.row?.address || '',
                  concentratorId: row.device_id,
                  concentratorName: deviceNames.get(row.device_id),
                  online: !row.still_out,
                },
                ev.clientX,
                ev.clientY,
              )
          : undefined
      }
      data-reason-request={isClientRequest ? 'true' : 'false'}
      data-short-drop={isShortDrop ? 'true' : 'false'}
      data-still-out={isStillOut ? 'true' : 'false'}
      className={rowClass(clickable, opening)}
      onClick={
        clickable
          ? (ev) => {
              if (
                (ev.target as HTMLElement).closest('button, a, input, select')
              )
                return;
              onOpen(row);
            }
          : undefined
      }
    >
      {cols.map((c, index) =>
        renderHistoryCell({
          row,
          colId: c.id,
          index,
          clickable,
          opening,
          val: historyCellValue(row, c.id, deviceNames),
          onOpen,
          onOpenEquipment,
        }),
      )}
    </tr>
  );
}

function HistoryToolbar({
  dropsText,
  period,
  onPeriodChange,
}: {
  dropsText: string;
  period: HistoryPeriod;
  onPeriodChange: (period: HistoryPeriod) => void;
}) {
  return (
    <div className="bar">
      <b>{dropsText}</b>
      <label>
        Período{' '}
        <select
          aria-label="Período"
          value={period}
          onChange={(e) => onPeriodChange(e.target.value as HistoryPeriod)}
        >
          {HISTORY_PERIODS.map((opt) => (
            <option key={opt.id} value={opt.id}>
              {opt.label}
            </option>
          ))}
        </select>
      </label>
    </div>
  );
}

function historyBlockState(
  data: HistoryData | undefined,
  content: React.ReactNode,
  retry: () => void,
): DataState {
  if (!data) return { state: 'loading' };
  if (data.error) {
    return {
      state: 'failed',
      reason: data.error,
      technical: 'Projeção local indisponível',
      retry,
    };
  }
  return { state: 'ready', content };
}

function HistoryContent(p: {
  cols: ReturnType<typeof historyColumns>;
  rows: PPSessionHistory[];
  allRows: PPSessionHistory[];
  total: number;
  page: number;
  busy: boolean;
  dropsToday: number | undefined;
  period: HistoryPeriod;
  devices: Device[] | undefined;
  allDevices: boolean;
  preference: ReturnType<typeof useTablePreference>;
  deviceNames: Map<string, string>;
  openingId: string;
  onPeriodChange: (period: HistoryPeriod) => void;
  onPageChange: (page: number) => void;
  onOpen: (row: PPSessionHistory) => void;
  onOpenEquipment?: (id: string) => void;
}) {
  const ws = useWorkspace();
  const dropsText =
    p.dropsToday !== undefined ? `${p.dropsToday} quedas hoje` : HISTORY_ABSENT;
  const footerSuffix = p.allDevices
    ? ' As de um concentrador só: ficha dele › PPP › Histórico.'
    : ' Todas as quedas da rede: Eventos › Quedas PPP.';
  return (
    <>
      <HistoryToolbar
        dropsText={dropsText}
        period={p.period}
        onPeriodChange={p.onPeriodChange}
      />
      <DataTable
        tableId="ppp-history"
        aria-label="Histórico"
        preference={p.preference}
        showConfig={PPP_HISTORY_SHOW_CONFIG}
        emptyMessage={() => 'Nenhuma queda no período'}
        filters={historyFilters(p.allRows, p.devices, p.allDevices)}
        service={{
          total: p.total,
          page: p.page,
          busy: p.busy,
          onPage: p.onPageChange,
          change: () => p.onPageChange(1),
        }}
      >
        <thead>
          <tr>
            {p.cols.map((c) => (
              <th key={c.id} data-column={c.id}>
                {c.label}
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {p.rows.map((row) =>
            cloneElement(
              renderHistoryRow({
                ws,
                row,
                cols: p.cols,
                deviceNames: p.deviceNames,
                opening: p.openingId === String(row.id),
                onOpen: p.onOpen,
                onOpenEquipment: p.onOpenEquipment,
              }),
              { key: row.id },
            ),
          )}
        </tbody>
      </DataTable>
      <p className="muted">
        {HISTORY_FOOTER_BASE}
        {footerSuffix}
      </p>
    </>
  );
}

function resolveFilterDevice(
  device: string | undefined,
  devices: Device[] | undefined,
  concentrator: string | undefined,
) {
  if (device) return device;
  return devices?.find((d) => d.name === concentrator)?.id || '';
}

export function PPPHistoryPanel(p: PPPHistoryPanelProps) {
  const [localPeriod, setLocalPeriod] = useState<HistoryPeriod>('today');
  const [page, setPage] = useState(1);
  const [reload, bump] = useState(0);
  const [openingId, setOpeningId] = useOpeningRow(p.active !== false);
  const navigation = useContext(SessionRoute);
  const period = p.period ?? localPeriod;
  const setPeriod = (next: HistoryPeriod) => {
    setPage(1);
    if (p.onPeriodChange) p.onPeriodChange(next);
    else setLocalPeriod(next);
  };
  const allDevices = !p.device;
  const cols = historyColumns(allDevices);
  const preference = useTablePreference(
    'ppp-history' + (p.device ? '-device' : '-all'),
    {
      columns: cols
        .slice(1)
        .filter((c) => !c.optional)
        .map((c) => c.id),
      filters: {},
      search: '',
      sort: null,
      manual: [],
      page_size: 50,
    },
  );
  const deviceNames = new Map((p.devices || []).map((d) => [d.id, d.name]));
  const deviceId = resolveFilterDevice(
    p.device,
    p.devices,
    preference.state.filters.concentrator,
  );
  const data = useHistoryData({
    profile: p.profile,
    activation: p.activation,
    deviceId,
    reason: preference.state.filters.reason || '',
    period,
    page,
    onResetPage: () => setPage(1),
    active: p.active,
    refresh: p.refresh,
    reload,
  });
  const rows = filterAndSortHistoryRows(
    data?.rows || [],
    preference.state.search,
    preference.state.sort,
    cols,
    deviceNames,
  );
  const openSession = (row: PPSessionHistory) => {
    const login = row.row?.login || row.login;
    if (!login) return;
    setOpeningId(String(row.id));
    navigation?.open({
      device: row.device_id || p.device || '',
      observation: '',
      row: row.row?.row_id || '',
      login,
      originPPP: allDevices,
    });
  };
  const content = (
    <HistoryContent
      cols={cols}
      rows={rows}
      allRows={data?.rows || []}
      total={data?.total || 0}
      page={page}
      busy={!data}
      dropsToday={data?.dropsToday}
      period={period}
      devices={p.devices}
      allDevices={allDevices}
      preference={preference}
      deviceNames={deviceNames}
      openingId={openingId}
      onPeriodChange={setPeriod}
      onPageChange={setPage}
      onOpen={openSession}
      onOpenEquipment={p.openEquipment}
    />
  );
  return (
    <DataBlock
      title={
        allDevices
          ? 'Quedas PPP de todos os concentradores'
          : 'Histórico de quedas'
      }
      source="local"
      age={readingAge(data?.at)}
      data={historyBlockState(data, content, () => bump((n) => n + 1))}
    />
  );
}
