import { type SetStateAction, useMemo, useState } from 'react';
import type {
  EventPeriod,
  EventRow,
  EventsResult,
  EventsView as EventsViewData,
} from '../../platform/wails/presentation';
import { Button } from '../../shared/ui/Button';
import {
  deviceRoute,
  useWorkspace,
  type WorkspaceActions,
} from '../../shared/workspace-context';
import { DeviceLink } from '../../shared/ui/ResourceLink';
import { DataBlock, type DataState } from '../../shared/ui/DataBlock';
import { DataTable } from '../../shared/ui/DataTable';
import { PageHeader } from '../../shared/ui/PageHeader';
import { Select } from '../../shared/ui/Select';
import type { TableFilter } from '../../shared/ui/table-model';
import { eventsShowConfig } from './events-show-config';
import { useTablePreference } from '../../shared/ui/table-preferences';
import {
  EVENT_KIND_OPTIONS,
  EVENT_PERIODS,
  EVENT_SOURCE_OPTIONS,
  EVENTS_FOOTER,
  EVENTS_PAGE_LIMIT,
  eventBlockAge,
  eventDetailText,
  eventDeviceOptions,
  eventDurationSeconds,
  eventDurationText,
  eventKindLabel,
  eventRowKey,
  eventSourceLabel,
  eventTimestamp,
  eventWhenText,
  matchesEventKindFilter,
} from './events-format';
import { useEventsData } from './use-events-data';

const DEFAULT_EVENT_COLUMNS = [
  'device',
  'kind',
  'subject',
  'detail',
  'duration',
  'source',
];

export type EventsViewProps = {
  profile: string;
  activation: string;
  connected: boolean;
  openEquipment: (id: string) => void;
  deviceId?: string;
  initialDeviceId?: string;
};

function renderEventRow(
  row: EventRow,
  index: number,
  openEquipment: (id: string) => void,
  singleDevice?: boolean,
  ws?: WorkspaceActions,
) {
  const key = eventRowKey(row, index);
  const stamp = eventTimestamp(row);
  const stampMs = stamp ? Date.parse(stamp) : NaN;
  const durationSec = eventDurationSeconds(row);
  const kindLabel = eventKindLabel(row.kind);
  return (
    <tr
      key={key}
      data-row-id={key}
      data-kind={row.kind}
      data-device-id={row.device_id}
      data-source={row.source}
      tabIndex={row.device_id ? 0 : undefined}
      onClick={(e) => {
        if (!row.device_id) return;
        if ((e.ctrlKey || e.metaKey) && ws) {
          ws.openInNewTab(
            deviceRoute(row.device_id),
            row.device || row.device_id,
            e.shiftKey,
          );
          return;
        }
        openEquipment(row.device_id);
      }}
      onContextMenu={(e) => {
        if (!row.device_id || !ws) return;
        e.preventDefault();
        const name = row.device || row.device_id;
        ws.openDeviceContextMenu(
          {
            id: row.device_id,
            name,
            address: '',
            revision: 0,
            active: true,
            inMaintenance: false,
          },
          e.clientX,
          e.clientY,
        );
      }}
    >
      <td data-number={Number.isFinite(stampMs) ? stampMs : ''}>
        {eventWhenText(row)}
      </td>
      {!singleDevice && (
        <td data-value={row.device || row.device_id || ''}>
          {row.device_id ? (
            <DeviceLink
              id={row.device_id}
              name={row.device || row.device_id}
              onOpen={openEquipment}
            />
          ) : (
            '—'
          )}
        </td>
      )}
      <td data-value={kindLabel}>
        {row.kind === 'OFFLINE' ? (
          <span className="st-off">OFFLINE</span>
        ) : (
          kindLabel
        )}
      </td>
      <td>{row.subject || '—'}</td>
      <td>{eventDetailText(row)}</td>
      <td data-number={durationSec ?? ''}>{eventDurationText(row)}</td>
      <td>{eventSourceLabel(row.source)}</td>
    </tr>
  );
}

function EventsWindowBar({
  offset,
  count,
  total,
  more,
  busy,
  onOffset,
}: {
  offset: number;
  count: number;
  total: number;
  more: boolean;
  busy: boolean;
  onOffset: (next: number) => void;
}) {
  const hasMore = more || offset + count < total;
  if (offset === 0 && !hasMore && total <= EVENTS_PAGE_LIMIT) return null;
  const start = count ? offset + 1 : 0;
  const end = offset + count;
  return (
    <div className="bar" role="status">
      <span className="muted">
        Mostrando {start}–{end} de {total || end} eventos (página de{' '}
        {EVENTS_PAGE_LIMIT})
      </span>
      {offset > 0 && (
        <Button
          disabled={busy}
          onClick={() => onOffset(Math.max(0, offset - EVENTS_PAGE_LIMIT))}
        >
          Mais recentes
        </Button>
      )}
      {hasMore && (
        <Button
          disabled={busy}
          onClick={() => onOffset(offset + EVENTS_PAGE_LIMIT)}
        >
          Mais antigos
        </Button>
      )}
    </div>
  );
}

function EventsTableContent({
  data,
  preference,
  filters,
  offset,
  busy,
  onOffset,
  openEquipment,
  singleDevice,
}: {
  data: EventsViewData;
  preference: ReturnType<typeof useTablePreference>;
  filters: TableFilter[];
  offset: number;
  busy: boolean;
  onOffset: (next: number) => void;
  openEquipment: (id: string) => void;
  singleDevice?: boolean;
}) {
  const rows = (data.rows || []).slice(0, EVENTS_PAGE_LIMIT);
  const ws = useWorkspace();
  return (
    <>
      <EventsWindowBar
        offset={offset}
        count={rows.length}
        total={data.total || rows.length}
        more={Boolean(data.more)}
        busy={busy}
        onOffset={onOffset}
      />
      <DataTable
        tableId={singleDevice ? 'device-events-history' : 'events'}
        aria-label={singleDevice ? 'Histórico do equipamento' : 'Eventos'}
        preference={preference}
        showConfig={eventsShowConfig(singleDevice ? 'historico' : 'eventos')}
        filters={filters}
        ready={!busy}
        emptyMessage={() => 'Nenhum evento encontrado para os filtros atuais.'}
      >
        <thead>
          <tr>
            <th data-column="when">Quando</th>
            {!singleDevice && <th data-column="device">Equipamento</th>}
            <th data-column="kind">Tipo</th>
            <th data-column="subject">Assunto</th>
            <th data-column="detail">Detalhe</th>
            <th data-column="duration">Duração</th>
            <th data-column="source">Fonte</th>
          </tr>
        </thead>
        <tbody>
          {rows.map((row, index) =>
            renderEventRow(row, index, openEquipment, singleDevice, ws),
          )}
        </tbody>
      </DataTable>
      <p className="muted">
        {singleDevice
          ? 'Os eventos deste equipamento: os mesmos de Eventos, já filtrados por ele. Inclui vínculo, desvínculo e senha recusada.'
          : EVENTS_FOOTER}
      </p>
    </>
  );
}

function eventsBlockState(p: {
  current?: EventsResult;
  previous?: EventsResult;
  hasFilter: boolean;
  content?: React.ReactNode;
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
      reason: 'Não foi possível carregar os eventos.',
      technical: p.current.code,
      retry: p.retry,
      previous: p.previous?.data ? p.content : undefined,
    };
  }
  if (!p.current.data.rows?.length && !p.hasFilter) {
    return {
      state: 'empty',
      message: 'Nenhum evento encontrado neste período.',
    };
  }
  return { state: 'ready', content: p.content };
}

function buildEventFilters(
  deviceOptions: { value: string; label: string }[],
  singleDevice?: boolean,
): TableFilter[] {
  const filters: TableFilter[] = [
    {
      id: 'kind',
      label: 'Tipo',
      options: EVENT_KIND_OPTIONS,
      matches: (row, value) =>
        matchesEventKindFilter(String(row.props['data-kind'] || ''), value),
    },
  ];
  if (!singleDevice) {
    filters.push({
      id: 'device',
      label: 'Equipamento',
      options: deviceOptions,
      matches: (row, value) =>
        String(row.props['data-device-id'] || '') === value,
    });
  }
  filters.push({
    id: 'source',
    label: 'Fonte',
    options: EVENT_SOURCE_OPTIONS,
    matches: (row, value) => String(row.props['data-source'] || '') === value,
  });
  return filters;
}

function activeEventQuery(
  filters: Record<string, string>,
  search: string,
  offset: number,
) {
  const kind = filters.kind || '';
  const deviceId = filters.device || '';
  const source = filters.source || '';
  const hasFilter = Boolean(kind || deviceId || source || search || offset > 0);
  return { kind, deviceId, source, hasFilter };
}

function EventsPageHeader({
  period,
  onPeriod,
}: {
  period: EventPeriod;
  onPeriod: (next: EventPeriod) => void;
}) {
  const ws = useWorkspace();
  return (
    <>
      <PageHeader title="Eventos gerais">
        {ws?.openAI && (
          <Button onClick={() => ws.openAI?.('eventos')}>Perguntar à IA</Button>
        )}
        <label>
          Período{' '}
          <Select
            aria-label="Período"
            value={period}
            onChange={(e) => onPeriod(e.target.value as EventPeriod)}
          >
            {EVENT_PERIODS.map((option) => (
              <option key={option.value} value={option.value}>
                {option.label}
              </option>
            ))}
          </Select>
        </label>
      </PageHeader>
      <div className="sp10" />
    </>
  );
}

function useNavigationDevicePreference(
  initialDeviceId: string | undefined,
  singleDevice: boolean,
  preference: ReturnType<typeof useTablePreference>,
) {
  const source = singleDevice ? '' : initialDeviceId || '';
  const [override, setOverride] = useState({ source, value: source });
  const activeNavDevice = override.source === source ? override.value : source;

  return useMemo(() => {
    if (!activeNavDevice) return preference;
    const mergedState = {
      ...preference.state,
      filters: { ...preference.state.filters, device: activeNavDevice },
    };
    return {
      ...preference,
      state: mergedState,
      change: (updater: SetStateAction<typeof preference.state>) => {
        const next =
          typeof updater === 'function' ? updater(mergedState) : updater;
        const nextDevice = next.filters.device || '';
        if (nextDevice !== activeNavDevice) {
          setOverride({ source, value: '' });
          const nextFilters = { ...next.filters };
          if (!nextDevice) delete nextFilters.device;
          const cleaned = { ...next, filters: nextFilters };
          if (JSON.stringify(cleaned) === JSON.stringify(preference.state)) {
            return;
          }
          preference.change(cleaned);
          return;
        }
        const savedFilters = { ...next.filters };
        if (preference.state.filters.device) {
          savedFilters.device = preference.state.filters.device;
        } else {
          delete savedFilters.device;
        }
        preference.change({ ...next, filters: savedFilters });
      },
    };
  }, [activeNavDevice, preference, source]);
}

function defaultEventsPreference(singleDevice: boolean) {
  return {
    columns: singleDevice
      ? DEFAULT_EVENT_COLUMNS.filter((c) => c !== 'device')
      : DEFAULT_EVENT_COLUMNS,
    filters: {},
    search: '',
    sort: null,
    manual: [],
    page_size: 50,
  };
}

export function EventsView({
  profile,
  activation,
  connected,
  openEquipment,
  deviceId: fixedDeviceId,
  initialDeviceId,
}: EventsViewProps) {
  const singleDevice = Boolean(fixedDeviceId);
  const [period, setPeriod] = useState<EventPeriod>('24h');
  const [container, setContainer] = useState<HTMLDivElement | null>(null);
  const storedPreference = useTablePreference(
    singleDevice ? 'device-events-history' : 'events',
    defaultEventsPreference(singleDevice),
  );
  const preference = useNavigationDevicePreference(
    initialDeviceId,
    singleDevice,
    storedPreference,
  );
  const baseQuery = activeEventQuery(
    preference.state.filters,
    preference.state.search,
    0,
  );
  const effectiveDeviceId = fixedDeviceId || baseQuery.deviceId;
  const filterKey = [
    profile,
    activation,
    period,
    effectiveDeviceId,
    baseQuery.kind,
    baseQuery.source,
  ].join('|');
  const [offsetState, setOffsetState] = useState({ key: filterKey, value: 0 });
  const offset = offsetState.key === filterKey ? offsetState.value : 0;
  const setOffset = (value: number) =>
    setOffsetState({ key: filterKey, value });
  const { current, previous, retry, readStatus } = useEventsData({
    profile,
    activation,
    connected,
    loaded: preference.loaded,
    period,
    deviceId: effectiveDeviceId,
    kind: baseQuery.kind,
    source: baseQuery.source,
    offset,
    container,
  });
  const activeData = current?.data || previous?.data;
  const filters = useMemo(
    () =>
      buildEventFilters(
        eventDeviceOptions(activeData?.devices, activeData?.rows || []),
        singleDevice,
      ),
    [activeData?.devices, activeData?.rows, singleDevice],
  );
  const hasFilter = baseQuery.hasFilter || offset > 0;
  const content = activeData ? (
    <EventsTableContent
      data={activeData}
      preference={preference}
      filters={filters}
      offset={offset}
      busy={!current}
      onOffset={setOffset}
      openEquipment={openEquipment}
      singleDevice={singleDevice}
    />
  ) : undefined;
  return (
    <div ref={setContainer}>
      {!singleDevice && (
        <EventsPageHeader period={period} onPeriod={setPeriod} />
      )}
      <DataBlock
        title={singleDevice ? 'Histórico do equipamento' : 'Eventos da rede'}
        source="coleta local"
        age={eventBlockAge(activeData?.at)}
        readStatus={readStatus}
        data={eventsBlockState({
          current,
          previous,
          hasFilter,
          content,
          retry,
        })}
      />
    </div>
  );
}
