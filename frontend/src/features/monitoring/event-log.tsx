import { useState } from 'react';
import type { EventRow } from '../../platform/wails/events';
import {
  deviceLogAPI,
  type DeviceLogResult,
  type LogRow,
} from '../../platform/wails/presentation';
import { useScreenRead } from '../../shared/hooks/use-screen-read';
import { deviceRoute, useWorkspace } from '../../shared/workspace-context';
import { eventRoute } from '../../shared/event-navigation';
import { PageHeader } from '../../shared/ui/PageHeader';
import { Button } from '../../shared/ui/Button';
import { DataBlock, type DataState } from '../../shared/ui/DataBlock';
import { LogTableSection } from '../equipment/device-log-tab';
import { DEVICE_LOG_PAGE_LIMIT } from '../equipment/device-log-format';
import { eventDestination, eventLogUnavailable } from './event-actions';
import { eventTitle, eventTimestamp, eventWhenText } from './events-format';

type EventLogProps = {
  profile: string;
  activation: string;
  connected: boolean;
  row: EventRow;
  embedded?: boolean;
};
const FIVE_MINUTES = 5 * 60 * 1000;

function useEventLog(p: EventLogProps, disabled: string, doc?: Document) {
  const [offset, setOffset] = useState(0);
  const [stored, setStored] = useState<{
    key: string;
    result: DeviceLogResult;
  }>();
  const eventAt = Date.parse(eventTimestamp(p.row));
  const start = eventAt - FIVE_MINUTES;
  const end = eventAt + FIVE_MINUTES;
  const key = JSON.stringify([p.profile, p.activation, p.row.event_id, offset]);
  const readStatus = useScreenRead({
    doc,
    enabled: !disabled && Boolean(p.profile) && Number.isFinite(eventAt),
    cadence: p.connected && p.row.state === 'open' ? 10_000 : 0,
    scope: key,
    read: async (current) => {
      const result = await deviceLogAPI
        .list(p.profile, p.activation, {
          device_id: p.row.device_id,
          from: new Date(start).toISOString(),
          to: new Date(end).toISOString(),
          offset,
          limit: DEVICE_LOG_PAGE_LIMIT,
        })
        .catch(() => ({
          code: 'SERVICE_UNAVAILABLE',
          profile_id: p.profile,
          activation_id: p.activation,
        }));
      if (current()) setStored({ key, result });
    },
  });
  return {
    result: stored?.key === key ? stored.result : undefined,
    offset,
    setOffset,
    readStatus,
  };
}

function logBelongsToEvent(log: LogRow, row: EventRow) {
  const subjectMatches =
    row.subject &&
    log.message.toLowerCase().includes(row.subject.toLowerCase());
  const logKind = log.event.toUpperCase();
  return Boolean(
    subjectMatches &&
    (logKind === row.kind ||
      (row.subject_kind === 'port' && log.category === 'interface')),
  );
}

function eventLogState(
  p: ReturnType<typeof useEventLog>,
  row: EventRow,
  disabled: string,
  label: React.ReactNode,
): DataState {
  if (disabled) return { state: 'empty', message: disabled };
  if (!p.result) return { state: 'loading' };
  if (p.result.code !== 'OK' || !p.result.data)
    return {
      state: 'failed',
      reason: 'Não foi possível carregar as linhas salvas.',
      technical: p.result.code,
      retry: p.readStatus.retry,
    };
  return {
    state: 'ready',
    content: (
      <>
        {label}
        <LogTableSection
          deviceId={row.device_id}
          data={p.result.data}
          eventContext={{
            matches: (line) => logBelongsToEvent(line, row),
            title: eventTitle(row),
          }}
          offset={p.offset}
          busy={false}
          onOffset={p.setOffset}
          emptyText={
            row.source === 'collector'
              ? 'O roteador não escreveu nada no log neste horário. O evento veio da leitura do coletor.'
              : 'Nenhuma linha salva neste horário.'
          }
        />
      </>
    ),
  };
}

export function EventLog(p: EventLogProps) {
  const disabled = eventLogUnavailable(p.row);
  const [surface, setSurface] = useState<HTMLDivElement | null>(null);
  const data = useEventLog(p, disabled, surface?.ownerDocument);
  return (
    <div ref={setSurface}>
      {!p.embedded && (
        <PageHeader title={p.row.device || 'Log do equipamento'} />
      )}
      <DataBlock
        title="Log do equipamento"
        source="SSH · guardado"
        readStatus={data.readStatus}
        data={eventLogState(
          data,
          p.row,
          disabled,
          <LogWindowLabel row={p.row} />,
        )}
      />
    </div>
  );
}

function LogWindowLabel({ row }: { row: EventRow }) {
  const ws = useWorkspace();
  const seconds = new Date(eventTimestamp(row)).getSeconds();
  const stamp =
    eventWhenText(row) +
    (seconds ? `:${String(seconds).padStart(2, '0')}` : '');
  return (
    <div className="bar event-log-window">
      <span>
        Em volta de <strong>{stamp}</strong>, 5 min antes e depois ·{' '}
        <Button
          className="link-control"
          onClick={() => ws?.openRoute?.(eventRoute(eventDestination(row)))}
        >
          {eventTitle(row)}
        </Button>
      </span>
      <span className="grow" />
      <Button
        onClick={() => ws?.openRoute?.(deviceRoute(row.device_id, 'Log'))}
      >
        Ver o log inteiro
      </Button>
    </div>
  );
}
