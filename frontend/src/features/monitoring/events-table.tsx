import { useState } from 'react';
import type {
  EventRow,
  EventsView as EventsViewData,
  EventPeriod,
} from '../../platform/wails/events';
import { Button } from '../../shared/ui/Button';
import {
  useWorkspace,
  type WorkspaceActions,
} from '../../shared/workspace-context';
import { DeviceLink } from '../../shared/ui/ResourceLink';
import { DataTable } from '../../shared/ui/DataTable';
import type { TableFilter } from '../../shared/ui/table-model';
import type { useTablePreference } from '../../shared/ui/table-preferences';
import { eventsShowConfig } from './events-show-config';
import { EventContextMenu } from './event-context-menu';
import { eventRowActions, type EventMenuTarget } from './event-actions';
import {
  EventDurationCell,
  EventPriorityLabel,
  EventPriorityFilters,
} from './event-priority';
import type { useEventPriority } from './event-priority-state';
import {
  EVENTS_FOOTER,
  EVENTS_PAGE_LIMIT,
  eventDetailText,
  eventDurationSeconds,
  eventTitle,
  eventRowKey,
  eventSourceLabel,
  eventTimestamp,
  eventWhenText,
} from './events-format';

function eventHeaders(singleDevice?: boolean) {
  return (
    <thead>
      <tr>
        <th data-column="when">Quando</th>
        <th data-column="priority">Prioridade</th>
        {!singleDevice && <th data-column="device">Equipamento</th>}
        <th data-column="kind">Tipo</th>
        <th data-column="subject">Assunto</th>
        <th data-column="detail">Detalhe</th>
        <th data-column="clients">Clientes</th>
        <th data-column="duration">Duração</th>
        <th data-column="source">Fonte</th>
      </tr>
    </thead>
  );
}

function renderEventRow(p: {
  row: EventRow;
  index: number;
  openEquipment: (id: string) => void;
  singleDevice?: boolean;
  ws?: WorkspaceActions;
  menu: (target: EventMenuTarget) => void;
  menuRow?: EventRow;
}) {
  const { row, index, openEquipment, singleDevice, ws, menu, menuRow } = p;
  const key = eventRowKey(row, index);
  const stampMs = Date.parse(eventTimestamp(row));
  const durationSec = eventDurationSeconds(row);
  const kindLabel = eventTitle(row);
  return (
    <tr
      key={key}
      data-row-id={key}
      data-kind={row.kind}
      data-event-menu-open={
        Boolean(row.event_id && row.event_id === menuRow?.event_id) || undefined
      }
      data-device-id={row.device_id}
      data-source={row.source}
      {...eventRowActions(row, ws, menu)}
    >
      <td data-number={Number.isFinite(stampMs) ? stampMs : ''}>
        {eventWhenText(row)}
      </td>
      <td>
        <EventPriorityLabel severity={row.severity} />
      </td>
      {!singleDevice && (
        <td data-value={row.device || row.device_id || ''}>
          {row.device_id ? (
            <DeviceLink
              as="link"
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
          <span className="st-off">{kindLabel}</span>
        ) : (
          kindLabel
        )}
      </td>
      <td>{row.subject || '—'}</td>
      <td>
        <span className="event-detail-text" title={eventDetailText(row)}>
          {eventDetailText(row)}
        </span>
      </td>
      <td data-number={row.clients ?? ''}>
        {row.clients ?? (
          <abbr title="Quantidade desconhecida nesta leitura">—</abbr>
        )}
      </td>
      <td data-number={durationSec ?? ''}>
        <EventDurationCell row={row} />
      </td>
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

function EventsEmpty(p: {
  priority: ReturnType<typeof useEventPriority>;
  counts?: EventsViewData['counts'];
  period: EventPeriod;
  singleDevice?: boolean;
}) {
  if (!p.priority.onlyHigh || p.singleDevice)
    return 'Nenhum evento encontrado para os filtros atuais.';
  return (
    <>
      Nenhum evento Crítico ou Médio{' '}
      {p.period === '24h' ? 'nas últimas 24 h' : 'neste período'}.{' '}
      {Boolean(p.counts?.low) && (
        <Button onClick={() => p.priority.toggle('low')}>
          Ver {p.counts?.low} de prioridade Baixa
        </Button>
      )}
    </>
  );
}

export function EventsTableContent({
  data,
  preference,
  filters,
  offset,
  busy,
  onOffset,
  openEquipment,
  singleDevice,
  priority,
  period,
}: {
  data: EventsViewData;
  preference: ReturnType<typeof useTablePreference>;
  filters: TableFilter[];
  offset: number;
  busy: boolean;
  onOffset: (next: number) => void;
  openEquipment: (id: string) => void;
  singleDevice?: boolean;
  priority: ReturnType<typeof useEventPriority>;
  period: EventPeriod;
}) {
  const rows = (data.rows || []).slice(0, EVENTS_PAGE_LIMIT);
  const ws = useWorkspace();
  const [menu, setMenu] = useState<EventMenuTarget>();
  const filter = (key: 'kind' | 'device', value: string) => {
    preference.change((current) => ({
      ...current,
      filters: { ...current.filters, [key]: value },
    }));
  };
  return (
    <>
      {!singleDevice && (
        <EventPriorityFilters counts={data.counts} {...priority} />
      )}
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
        emptyMessage={() => (
          <EventsEmpty
            priority={priority}
            counts={data.counts}
            singleDevice={singleDevice}
            period={period}
          />
        )}
      >
        {eventHeaders(singleDevice)}
        <tbody>
          {rows.map((row, index) =>
            renderEventRow({
              row,
              index,
              openEquipment,
              singleDevice,
              ws,
              menuRow: menu?.row,
              menu: setMenu,
            }),
          )}
        </tbody>
      </DataTable>
      {menu && (
        <EventContextMenu
          target={menu}
          onClose={() => setMenu(undefined)}
          filter={filter}
          singleDevice={singleDevice}
        />
      )}
      <p className="muted">
        {singleDevice
          ? 'Os eventos deste equipamento: os mesmos de Eventos, já filtrados por ele. Inclui vínculo, desvínculo e senha recusada.'
          : EVENTS_FOOTER}
      </p>
    </>
  );
}
