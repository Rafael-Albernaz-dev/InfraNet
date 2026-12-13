import { type SetStateAction, useMemo, useState } from 'react';
import type {
  EventPeriod,
  EventsResult,
} from '../../platform/wails/presentation';
import { Button } from '../../shared/ui/Button';
import { useWorkspace } from '../../shared/workspace-context';
import { DataBlock, type DataState } from '../../shared/ui/DataBlock';
import { PageHeader } from '../../shared/ui/PageHeader';
import { Select } from '../../shared/ui/Select';
import type { TableFilter } from '../../shared/ui/table-model';
import { useTablePreference } from '../../shared/ui/table-preferences';
import {
  EVENT_KIND_OPTIONS,
  EVENT_PERIODS,
  eventBlockAge,
  eventDeviceOptions,
  matchesEventKindFilter,
} from './events-format';
import { useEventsData } from './use-events-data';
import { EventsTableContent } from './events-table';
import { useEventPriority } from './event-priority-state';
import './events-table.css';

const DEFAULT_EVENT_COLUMNS = [
  'priority',
  'device',
  'kind',
  'subject',
  'detail',
  'clients',
  'duration',
];

export type EventsViewProps = {
  profile: string;
  activation: string;
  connected: boolean;
  openEquipment: (id: string) => void;
  deviceId?: string;
  initialDeviceId?: string;
};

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
  return filters;
}

function activeEventQuery(
  filters: Record<string, string>,
  search: string,
  offset: number,
) {
  const kind = filters.kind || '';
  const deviceId = filters.device || '';
  const hasFilter = Boolean(kind || deviceId || search || offset > 0);
  return { kind, deviceId, hasFilter };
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
          <Button
            className="event-list-ask"
            onClick={() => ws.openAI?.('eventos')}
          >
            Perguntar à IA
          </Button>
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

function useEventPageOffset(key: string) {
  const [state, setState] = useState({ key, value: 0 });
  const offset = state.key === key ? state.value : 0;
  return { offset, setOffset: (value: number) => setState({ key, value }) };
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
  const priority = useEventPriority();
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
  const paging = useEventPageOffset(
    [
      profile,
      activation,
      period,
      effectiveDeviceId,
      baseQuery.kind,
      priority.levels.join(','),
      priority.openOnly,
    ].join('|'),
  );
  const { offset, setOffset } = paging;
  const { current, previous, retry, readStatus } = useEventsData({
    profile,
    activation,
    connected,
    loaded: preference.loaded,
    period,
    deviceId: effectiveDeviceId,
    kind: baseQuery.kind,
    priority: singleDevice ? undefined : priority.levels,
    openOnly: !singleDevice && priority.openOnly,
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
  const hasFilter = !singleDevice || baseQuery.hasFilter;
  const block = singleDevice
    ? { className: 'event-list', title: 'Histórico do equipamento' }
    : { className: 'event-list event-list-general', title: 'Eventos da rede' };
  const content = activeData ? (
    <EventsTableContent
      data={activeData}
      preference={preference}
      filters={filters}
      offset={offset}
      priority={priority}
      period={period}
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
        {...block}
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
