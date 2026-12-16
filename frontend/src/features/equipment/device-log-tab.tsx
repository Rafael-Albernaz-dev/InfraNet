import { useLogMenu } from './log-context-menu';
import { useState, type ReactNode } from 'react';
import type {
  DeviceLogResult,
  DeviceLogView,
  LogPeriod,
  LogRow,
} from '../../platform/wails/presentation';
import { Button } from '../../shared/ui/Button';
import { DataBlock, type DataState } from '../../shared/ui/DataBlock';
import { DataTable } from '../../shared/ui/DataTable';
import { Select } from '../../shared/ui/Select';
import { StateNotice } from '../../shared/ui/StateNotice';
import type { Device } from './equipment-api';
import { LOG_SHOW_CONFIG, logShowRowAttrs } from './log-show-config';
import {
  DEVICE_LOG_FOOTER,
  DEVICE_LOG_PAGE_LIMIT,
  LOG_CATEGORIES,
  LOG_PERIODS,
  logCategoryLabel,
  logEventLabel,
  logRepeatText,
  logRowKey,
  logSeverityLabel,
  logWhenStamp,
  logWhenText,
} from './device-log-format';
import { useDeviceLog } from './use-device-log';
import './device-log.css';

export type DeviceLogTabProps = {
  profile: string;
  activation: string;
  device: Device;
  connected: boolean;
};

type LogEventContext = { matches: (row: LogRow) => boolean; title: string };

function logTableEvent(row: LogRow, context?: LogEventContext) {
  if (context?.matches(row)) return context.title;
  return row.event ? <a href="#eventos">{logEventLabel(row.event)}</a> : '—';
}

function renderLogRow(
  menu: ReturnType<typeof useLogMenu>,
  row: LogRow,
  index: number,
  context?: LogEventContext,
) {
  const marked = Boolean(context?.matches(row));
  const key = logRowKey(row, index);
  const stamp = logWhenStamp(row);
  const stampMs = stamp ? Date.parse(stamp) : NaN;
  const sevLabel = logSeverityLabel(row.severity);
  return (
    <tr
      key={key}
      onContextMenu={menu(row)}
      tabIndex={0}
      data-row-id={key}
      {...logShowRowAttrs(row)}
      data-event-log-mark={marked || undefined}
    >
      <td data-number={Number.isFinite(stampMs) ? stampMs : ''}>
        {logWhenText(row)}
      </td>
      <td>{logCategoryLabel(row.category)}</td>
      <td data-value={sevLabel}>
        {row.severity === 'error' ? (
          <span className="st-off">{sevLabel}</span>
        ) : (
          sevLabel
        )}
      </td>
      <td>
        <span className="mono">{row.message}</span>
      </td>
      <td>{logTableEvent(row, context)}</td>
      <td data-number={row.repeat > 1 ? row.repeat : ''}>
        {logRepeatText(row.repeat)}
      </td>
    </tr>
  );
}

function LogWindowBar(p: {
  offset: number;
  count: number;
  total: number;
  more: boolean;
  busy: boolean;
  onOffset: (next: number) => void;
}) {
  const hasOlder = p.more || p.offset + p.count < p.total;
  if (p.offset === 0 && !hasOlder && p.total <= DEVICE_LOG_PAGE_LIMIT) {
    return null;
  }
  const first = p.count ? p.offset + 1 : 0;
  const last = p.offset + p.count;
  return (
    <div className="bar" role="status">
      <span className="muted">
        Linhas {first}–{last} de {p.total || last} (limite{' '}
        {DEVICE_LOG_PAGE_LIMIT})
      </span>
      {p.offset > 0 && (
        <Button
          disabled={p.busy}
          onClick={() =>
            p.onOffset(Math.max(0, p.offset - DEVICE_LOG_PAGE_LIMIT))
          }
        >
          Mais recentes
        </Button>
      )}
      {hasOlder && (
        <Button
          disabled={p.busy}
          onClick={() => p.onOffset(p.offset + DEVICE_LOG_PAGE_LIMIT)}
        >
          Mais antigas
        </Button>
      )}
    </div>
  );
}

function LogControls(p: {
  category: string;
  onCategory: (value: string) => void;
  period: LogPeriod;
  onPeriod: (value: LogPeriod) => void;
  exporting: boolean;
  live: boolean;
  onExport: () => void;
}) {
  return (
    <>
      <div
        className="chips log-chips"
        role="group"
        aria-label="Categorias do log"
      >
        {LOG_CATEGORIES.map((item) => (
          <Button
            key={item.value}
            className={p.category === item.value ? 'on' : undefined}
            aria-pressed={p.category === item.value}
            onClick={() => p.onCategory(item.value)}
          >
            {item.label}
          </Button>
        ))}
      </div>
      <div className="bar">
        <label>
          Período{' '}
          <Select
            aria-label="Período do log"
            value={p.period}
            onChange={(e) => p.onPeriod(e.target.value as LogPeriod)}
          >
            {LOG_PERIODS.map((opt) => (
              <option key={opt.value} value={opt.value}>
                {opt.label}
              </option>
            ))}
          </Select>
        </label>
        <span className="grow" />
        {p.live && (
          <span className="ch-vivo on">
            <i />
            Ao vivo
          </span>
        )}
        <Button disabled={p.exporting} onClick={p.onExport}>
          Exportar
        </Button>
      </div>
    </>
  );
}

export function LogTableSection(p: {
  deviceId: string;
  data: DeviceLogView;
  eventContext?: LogEventContext;
  emptyText?: string;
  offset: number;
  busy: boolean;
  onOffset: (next: number) => void;
}) {
  const menu = useLogMenu(p.deviceId);
  const rows = (p.data.rows || []).slice(0, DEVICE_LOG_PAGE_LIMIT);
  return (
    <>
      <LogWindowBar
        offset={p.offset}
        count={rows.length}
        total={p.data.total || rows.length}
        more={Boolean(p.data.more)}
        busy={p.busy}
        onOffset={p.onOffset}
      />
      <DataTable
        tableId={`${p.eventContext ? 'event-log' : 'log'}-${p.deviceId}`}
        className="device-log-table"
        aria-label="Log do equipamento"
        defaultColumns={['when', 'severity', 'message', 'event']}
        showConfig={p.eventContext ? undefined : LOG_SHOW_CONFIG}
        ready={!p.busy}
        emptyMessage={() => p.emptyText || 'Nenhuma linha de log encontrada'}
      >
        <thead>
          <tr>
            <th data-column="when">Quando</th>
            <th data-column="category">Categoria</th>
            <th data-column="severity">Severidade</th>
            <th data-column="message">Mensagem</th>
            <th data-column="event">Evento</th>
            <th data-column="repeat">Repetida</th>
          </tr>
        </thead>
        <tbody>
          {rows.map((row, index) =>
            renderLogRow(menu, row, index, p.eventContext),
          )}
        </tbody>
      </DataTable>
      {p.eventContext && rows.some(p.eventContext.matches) && (
        <p className="muted">As linhas marcadas são as deste evento.</p>
      )}
    </>
  );
}

function logBlockState(p: {
  current?: DeviceLogResult;
  previous?: DeviceLogResult;
  content?: ReactNode;
  retry: () => void;
}): DataState {
  if (!p.current) {
    if (p.previous?.data && p.content) {
      return { state: 'refreshing', content: p.content };
    }
    return { state: 'loading' };
  }
  if (p.current.code !== 'OK' || !p.current.data) {
    return {
      state: 'failed',
      reason: 'Não foi possível carregar o log do equipamento.',
      technical: p.current.code,
      retry: p.retry,
      previous: p.previous?.data ? p.content : undefined,
    };
  }
  return { state: 'ready', content: p.content };
}

export function DeviceLogTab({
  profile,
  activation,
  device,
  connected,
}: DeviceLogTabProps) {
  const [category, setCategory] = useState('');
  const [period, setPeriod] = useState<LogPeriod>('1h');
  const [container, setContainer] = useState<HTMLDivElement | null>(null);
  const filterKey = [profile, activation, device.id, category, period].join(
    '|',
  );
  const [offsetState, setOffsetState] = useState({ key: filterKey, value: 0 });
  const offset = offsetState.key === filterKey ? offsetState.value : 0;
  const setOffset = (value: number) =>
    setOffsetState({ key: filterKey, value });

  const {
    current,
    previous,
    retry,
    readStatus,
    cpeNotice,
    exporting,
    exportFeedback,
    onExport,
  } = useDeviceLog({
    profile,
    activation,
    device,
    connected,
    category,
    problems: false,
    period,
    offset,
    container,
  });

  const activeData = current?.data || previous?.data;
  const live = connected && !cpeNotice;
  const content = activeData ? (
    <>
      {cpeNotice && <StateNotice>{cpeNotice}</StateNotice>}
      {exportFeedback && (
        <StateNotice error={exportFeedback.error}>
          {exportFeedback.text}
        </StateNotice>
      )}
      <LogControls
        category={category}
        onCategory={setCategory}
        period={period}
        onPeriod={setPeriod}
        exporting={exporting}
        live={live}
        onExport={() => void onExport()}
      />
      <LogTableSection
        deviceId={device.id}
        data={activeData}
        offset={offset}
        busy={!current}
        onOffset={setOffset}
      />
    </>
  ) : undefined;

  return (
    <div ref={setContainer}>
      <DataBlock
        title="Log do equipamento"
        note={DEVICE_LOG_FOOTER}
        source={live ? 'SSH' : 'leitura salva'}
        age={live ? 'ao vivo' : undefined}
        readStatus={readStatus}
        data={logBlockState({ current, previous, content, retry })}
      />
    </div>
  );
}
