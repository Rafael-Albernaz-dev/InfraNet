import { useScreenRead } from '../../shared/hooks/use-screen-read';
import { useEffect, useMemo, useRef, useState } from 'react';
import {
  deviceLogAPI,
  type DeviceLogInput,
  type DeviceLogResult,
  type DeviceLogView,
  type LogPeriod,
  type LogRow,
} from '../../platform/wails/presentation';
import { Button } from '../../shared/ui/Button';
import { Checkbox } from '../../shared/ui/Checkbox';
import { DataBlock, type DataState } from '../../shared/ui/DataBlock';
import { DataTable } from '../../shared/ui/DataTable';
import { PageHeader } from '../../shared/ui/PageHeader';
import { Select } from '../../shared/ui/Select';
import { StateNotice } from '../../shared/ui/StateNotice';
import type { TableFilter } from '../../shared/ui/table-model';
import {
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
} from '../equipment/device-log-format';

const ALL_LOGS_FOOTER =
  'Junta numa lista só o log que cada equipamento mostra na aba Log da ficha. ' +
  'Mesma leitura (a cada 1 min pela conexão aberta), mesma retenção (90 dias) ' +
  'e a mesma máscara de login e MAC na exportação.';

const SEVERITY_OPTIONS = [
  { value: 'info', label: 'info' },
  { value: 'warning', label: 'aviso' },
  { value: 'error', label: 'erro' },
];

export type AllLogsViewProps = {
  profile: string;
  activation: string;
  connected: boolean;
  openEquipment: (id: string) => void;
};

type LogEntry = {
  scope: string;
  queryKey: string;
  result: DeviceLogResult;
};

function renderAllLogRow(
  row: LogRow,
  index: number,
  openEquipment: (id: string) => void,
) {
  const key = `${row.device_id || ''}|${logRowKey(row, index)}`;
  const stamp = logWhenStamp(row);
  const stampMs = stamp ? Date.parse(stamp) : NaN;
  const sevLabel = logSeverityLabel(row.severity);
  const deviceLabel = row.device || row.device_id || '—';
  return (
    <tr
      key={key}
      data-row-id={key}
      data-device-id={row.device_id || ''}
      data-category={row.category || ''}
      data-severity={row.severity || ''}
    >
      <td data-number={Number.isFinite(stampMs) ? stampMs : ''}>
        {logWhenText(row)}
      </td>
      <td data-value={deviceLabel}>
        {row.device_id ? (
          <Button
            className="link-control"
            onClick={() => openEquipment(row.device_id!)}
          >
            {deviceLabel}
          </Button>
        ) : (
          '—'
        )}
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
      <td>
        {row.event ? <a href="#eventos">{logEventLabel(row.event)}</a> : '—'}
      </td>
      <td data-number={row.repeat > 1 ? row.repeat : ''}>
        {logRepeatText(row.repeat)}
      </td>
    </tr>
  );
}

function buildAllLogFilters(rows: LogRow[]): TableFilter[] {
  const seen = new Map<string, string>();
  for (const row of rows) {
    if (row.device_id && !seen.has(row.device_id)) {
      seen.set(row.device_id, row.device || row.device_id);
    }
  }
  const deviceOptions = Array.from(seen.entries())
    .sort((a, b) => a[1].localeCompare(b[1], 'pt-BR'))
    .map(([value, label]) => ({ value, label }));
  return [
    {
      id: 'device',
      label: 'Equipamento',
      options: deviceOptions,
      matches: (row, value) =>
        String(row.props['data-device-id'] || '') === value,
    },
    {
      id: 'category',
      label: 'Categoria',
      options: LOG_CATEGORIES.filter((c) => c.value !== ''),
      matches: (row, value) =>
        String(row.props['data-category'] || '') === value,
    },
    {
      id: 'severity',
      label: 'Severidade',
      options: SEVERITY_OPTIONS,
      matches: (row, value) =>
        String(row.props['data-severity'] || '') === value,
    },
  ];
}

function useAllLogsData(p: {
  profile: string;
  activation: string;
  connected: boolean;
  problems: boolean;
  period: LogPeriod;
  offset: number;
  container: HTMLDivElement | null;
}) {
  const [stored, setStored] = useState<LogEntry>();
  const [lastValid, setLastValid] = useState<LogEntry>();
  const scope = `${p.profile}|${p.activation}`;
  const queryKey = [scope, p.problems ? '1' : '0', p.period, p.offset].join(
    '|',
  );
  const readStatus = useScreenRead({
    doc: p.container?.ownerDocument,
    enabled: Boolean(p.profile),
    scope: queryKey,
    cadence: p.connected ? 10_000 : 0,
    read: async (current) => {
      const req: DeviceLogInput = {
        device_id: '',
        period: p.period,
        limit: DEVICE_LOG_PAGE_LIMIT,
      };
      if (p.problems) req.problems = true;
      if (p.offset > 0) req.offset = p.offset;
      const result = await deviceLogAPI
        .list(p.profile, p.activation, req)
        .catch((): DeviceLogResult => ({
          code: 'SERVICE_UNAVAILABLE',
          profile_id: p.profile,
          activation_id: p.activation,
        }));
      if (!current()) return;
      if (
        result.code === 'OK' &&
        (result.profile_id !== p.profile ||
          result.activation_id !== p.activation)
      )
        return;
      const entry = { scope, queryKey, result };
      setStored(entry);
      if (result.code === 'OK' && result.data) setLastValid(entry);
    },
  });
  return {
    current: stored?.queryKey === queryKey ? stored.result : undefined,
    previous: lastValid?.scope === scope ? lastValid.result : undefined,
    retry: readStatus.retry,
    readStatus,
  };
}

function AllLogsTable({
  data,
  busy,
  filters,
  openEquipment,
}: {
  data: DeviceLogView;
  busy: boolean;
  filters: TableFilter[];
  openEquipment: (id: string) => void;
}) {
  const rows = (data.rows || []).slice(0, DEVICE_LOG_PAGE_LIMIT);
  return (
    <>
      <DataTable
        tableId="events-all-logs"
        aria-label="Logs de todos os equipamentos"
        filters={filters}
        ready={!busy}
        emptyMessage={() => 'Nenhuma linha de log encontrada'}
      >
        <thead>
          <tr>
            <th data-column="when">Quando</th>
            <th data-column="device">Equipamento</th>
            <th data-column="category">Categoria</th>
            <th data-column="severity">Severidade</th>
            <th data-column="message">Mensagem</th>
            <th data-column="event">Evento</th>
            <th data-column="repeat">Repetida</th>
          </tr>
        </thead>
        <tbody>
          {rows.map((row, index) => renderAllLogRow(row, index, openEquipment))}
        </tbody>
      </DataTable>
      <p className="muted">{ALL_LOGS_FOOTER}</p>
    </>
  );
}

function allLogsBlockState(p: {
  current?: DeviceLogResult;
  previous?: DeviceLogResult;
  content?: React.ReactNode;
  retry: () => void;
}): DataState {
  if (!p.current) {
    if (p.previous?.data && p.content)
      return { state: 'refreshing', content: p.content };
    return { state: 'loading' };
  }
  if (p.current.code !== 'OK' || !p.current.data) {
    return {
      state: 'failed',
      reason: 'Não foi possível carregar os logs.',
      technical: p.current.code,
      retry: p.retry,
      previous: p.previous?.data ? p.content : undefined,
    };
  }
  return { state: 'ready', content: p.content };
}

function AllLogsToolbar(p: {
  problems: boolean;
  onProblems: (checked: boolean) => void;
  period: LogPeriod;
  onPeriod: (period: LogPeriod) => void;
  exporting: boolean;
  onExport: () => void;
}) {
  return (
    <div className="bar">
      <label>
        <Checkbox
          checked={p.problems}
          onChange={(e) => p.onProblems(e.target.checked)}
        />{' '}
        Só erros e avisos
      </label>
      <label>
        Período{' '}
        <Select
          aria-label="Período dos logs"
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
      <Button disabled={p.exporting} onClick={p.onExport}>
        Exportar
      </Button>
    </div>
  );
}

export function AllLogsView({
  profile,
  activation,
  connected,
  openEquipment,
}: AllLogsViewProps) {
  const [container, setContainer] = useState<HTMLDivElement | null>(null);
  const [problems, setProblems] = useState(false);
  const [period, setPeriod] = useState<LogPeriod>('1h');
  const [exporting, setExporting] = useState(false);
  const [feedback, setFeedback] = useState<{ text: string; error: boolean }>();
  const mounted = useRef(true);
  useEffect(() => {
    mounted.current = true;
    return () => {
      mounted.current = false;
    };
  }, []);
  const { current, previous, retry, readStatus } = useAllLogsData({
    container,
    connected,
    profile,
    activation,
    problems,
    period,
    offset: 0,
  });
  const activeData = current?.data || previous?.data;
  const filters = useMemo(
    () => buildAllLogFilters(activeData?.rows || []),
    [activeData?.rows],
  );
  const onExport = async () => {
    setExporting(true);
    setFeedback(undefined);
    try {
      const code = await deviceLogAPI.export(profile, activation, {
        device_id: '',
        period,
        ...(problems ? { problems: true } : {}),
      });
      if (!mounted.current || !code || code === 'EXPORT_CANCELLED') return;
      setFeedback(
        code === 'OK'
          ? { text: 'Arquivo salvo.', error: false }
          : { text: `Não foi possível exportar: ${code}`, error: true },
      );
    } catch {
      if (mounted.current) {
        setFeedback({
          text: 'Serviço indisponível. Tente novamente.',
          error: true,
        });
      }
    } finally {
      if (mounted.current) setExporting(false);
    }
  };
  const content = activeData ? (
    <>
      {feedback && (
        <StateNotice error={feedback.error}>{feedback.text}</StateNotice>
      )}
      <AllLogsToolbar
        problems={problems}
        onProblems={setProblems}
        period={period}
        onPeriod={setPeriod}
        exporting={exporting}
        onExport={() => void onExport()}
      />
      <AllLogsTable
        data={activeData}
        busy={!current}
        filters={filters}
        openEquipment={openEquipment}
      />
    </>
  ) : undefined;
  return (
    <div ref={setContainer}>
      <PageHeader title="Logs" />
      <p className="muted">
        O log de todos os equipamentos numa lista só. O de um equipamento: ficha
        › Log.
      </p>
      <DataBlock
        title="Logs de todos os equipamentos"
        source="coleta local"
        age={connected ? 'ao vivo' : undefined}
        readStatus={readStatus}
        data={allLogsBlockState({ current, previous, content, retry })}
      />
    </div>
  );
}
