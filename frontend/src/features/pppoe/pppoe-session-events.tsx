import { useState } from 'react';
import {
  eventsAPI,
  type EventRow,
  type EventsResult,
} from '../../platform/wails/events';
import { eventRoute } from '../../shared/event-navigation';
import { useScreenRead } from '../../shared/hooks/use-screen-read';
import { DataBlock, type DataState } from '../../shared/ui/DataBlock';
import { DataTable } from '../../shared/ui/DataTable';
import type { TableFilter } from '../../shared/ui/table-model';
import { useWorkspace } from '../../shared/workspace-context';
import type { Device } from '../equipment/equipment-api';
import { eventDestination } from '../monitoring/event-actions';
import { eventKindLabel } from '../monitoring/events-format';
import { formatDate } from '../equipment/network-format';
import {
  EventDurationCell,
  EventPriorityLabel,
} from '../monitoring/event-priority';
import { PPPReadingAge } from './ppp-reading-age';

type Props = {
  profile: string;
  activation: string;
  device: Device;
  login: string;
};

function SessionEventsTable({ rows }: { rows: EventRow[] }) {
  const ws = useWorkspace();
  return (
    <DataTable
      tableId="session-events"
      className="session-events-table"
      aria-label="Eventos deste login"
      filters={typeFilters(rows)}
      emptyMessage={() => 'Nenhum evento deste login no período'}
    >
      <thead>
        <tr>
          <th>Quando</th>
          <th>Prioridade</th>
          <th>Tipo</th>
          <th>Detalhe</th>
          <th>Duração</th>
        </tr>
      </thead>
      <tbody>
        {rows.map((event) => {
          const destination = eventDestination(event);
          const open =
            destination.id && ws?.openRoute
              ? () => ws.openRoute?.(eventRoute(destination))
              : undefined;
          const detail =
            event.reason_text || event.reason || event.after || '—';
          return (
            <tr
              key={
                destination.id ||
                [event.started_at, event.kind, event.subject].join('|')
              }
              tabIndex={open ? 0 : undefined}
              data-kind={event.kind}
              onDoubleClick={open}
              onKeyDown={
                open &&
                ((e) => {
                  if (e.key === 'Enter' && e.target === e.currentTarget) open();
                })
              }
            >
              <td data-number={Date.parse(event.started_at) || ''}>
                {formatDate(event.started_at)}
              </td>
              <td>
                <EventPriorityLabel severity={event.severity} />
              </td>
              <td>{eventKindLabel(event.kind)}</td>
              <td className="table-text-long" title={detail}>
                {detail}
              </td>
              <td>
                <EventDurationCell row={event} />
              </td>
            </tr>
          );
        })}
      </tbody>
    </DataTable>
  );
}

function typeFilters(rows: EventRow[]): TableFilter[] {
  const kinds = Array.from(new Set(rows.map((event) => event.kind)));
  return [
    {
      id: 'type',
      label: 'Tipo',
      options: kinds.map((kind) => ({
        value: kind,
        label: eventKindLabel(kind),
      })),
      matches: (row, kind) => row.props['data-kind'] === kind,
    },
  ];
}

function eventData(
  result: EventsResult | undefined,
  retry: () => void,
): DataState {
  if (!result) return { state: 'loading' };
  if (result.code !== 'OK' || !result.data)
    return {
      state: 'failed',
      reason: 'Não foi possível carregar os eventos deste login.',
      technical: result.code,
      retry,
    };
  return {
    state: 'ready',
    content: <SessionEventsTable rows={result.data.rows} />,
  };
}

export function SessionEventsBlock({
  profile,
  activation,
  device,
  login,
}: Props) {
  const [root, setRoot] = useState<HTMLDivElement | null>(null);
  const [stored, setStored] = useState<{ key: string; result: EventsResult }>();
  const key = JSON.stringify([profile, activation, device.id, login]);
  const result = stored?.key === key ? stored.result : undefined;
  const status = useScreenRead({
    doc: root?.ownerDocument,
    enabled: Boolean(root && profile && login),
    scope: key,
    cadence: 10_000,
    read: async (current) => {
      const next = await eventsAPI
        .list(profile, activation, {
          device_id: device.id,
          subject: login,
          period: '30d',
        })
        .catch(() => ({
          code: 'SERVICE_UNAVAILABLE',
          profile_id: profile,
          activation_id: activation,
        }));
      if (
        current() &&
        next.profile_id === profile &&
        next.activation_id === activation
      )
        setStored((last) =>
          next.code !== 'OK' && last?.key === key && last.result.code === 'OK'
            ? last
            : { key, result: next },
        );
    },
  });
  return (
    <DataBlock
      rootRef={setRoot}
      title="Eventos deste login"
      source="coleta local"
      note="Eventos cujo assunto é este login, nos últimos 30 dias."
      age={<PPPReadingAge at={result?.data?.at} />}
      data={eventData(result, status.retry)}
    />
  );
}
