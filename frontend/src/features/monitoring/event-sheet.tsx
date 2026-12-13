import type { EventRow } from '../../platform/wails/events';
import { eventAIScope } from '../../shared/event-navigation';
import { useWorkspace } from '../../shared/workspace-context';
import { PageHeader } from '../../shared/ui/PageHeader';
import { Button } from '../../shared/ui/Button';
import { DataBlock } from '../../shared/ui/DataBlock';
import { DataTable } from '../../shared/ui/DataTable';
import { DeviceLink } from '../../shared/ui/ResourceLink';
import { formatDate, formatDuration } from '../equipment/network-format';
import { eventDestination, eventLogUnavailable } from './event-actions';
import {
  eventDetailText,
  eventDurationText,
  eventSourceLabel,
  eventTitle,
} from './events-format';
import { EventPriorityLabel } from './event-priority';
import { useEventsClock } from './event-priority-state';
import { EventEvidenceColumn } from './event-sheet-evidence';
import './event-sheet.css';

function eventDateTime(raw: string) {
  const date = new Date(raw);
  return Number.isFinite(date.getTime())
    ? formatDate(raw) + `:${String(date.getSeconds()).padStart(2, '0')}`
    : '—';
}

function EventOpenAge({ started }: { started: string }) {
  const now = useEventsClock(true);
  const elapsed = Math.max(0, (now - Date.parse(started)) / 1000);
  if (!Number.isFinite(elapsed)) return '—';
  return `há ${formatDuration(elapsed)}`;
}

function certainty(row: EventRow) {
  if (row.details?.certainty) return row.details.certainty;
  if (row.confidence === 'confirmed') return 'Confirmado';
  if (row.confidence === 'probable' || row.source === 'inferred') {
    return 'Indício, sem confirmação direta';
  }
  return 'Não confirmada';
}

function EventDetails({ row }: { row: EventRow }) {
  const point = row.state === 'point';
  const open = row.state === 'open';
  return (
    <>
      <dl className="kv event-details">
        <dt>Equipamento</dt>
        <dd>
          {row.device_id ? (
            <DeviceLink as="link" id={row.device_id} name={row.device} />
          ) : (
            'Rede da empresa'
          )}
        </dd>
        {row.subject && (
          <>
            <dt>Assunto</dt>
            <dd>{row.subject}</dd>
          </>
        )}
        <dt>Prioridade</dt>
        <dd>
          <EventPriorityLabel severity={row.severity} />
        </dd>
        {row.severity_reason && (
          <>
            <dt>Por que esta prioridade</dt>
            <dd>{row.severity_reason}</dd>
          </>
        )}
        <dt>Situação</dt>
        <dd>
          {open ? <span className="st-aviso">Em curso</span> : 'Encerrado'}
        </dd>
        <dt>{point ? 'Visto por último' : 'Começou'}</dt>
        <dd>
          {point
            ? formatDate(row.last_seen_at || row.started_at)
            : eventDateTime(row.started_at)}
        </dd>
        {open && (
          <>
            <dt>Aberto</dt>
            <dd>
              <EventOpenAge started={row.started_at} />
            </dd>
          </>
        )}
        {!open && !point && row.ended_at && (
          <>
            <dt>Terminou</dt>
            <dd>{eventDateTime(row.ended_at)}</dd>
          </>
        )}
        {!open && (
          <>
            <dt>Duração</dt>
            <dd>{eventDurationText(row)}</dd>
          </>
        )}
        <dt>Certeza</dt>
        <dd>{certainty(row)}</dd>
      </dl>
      {point && <p>{eventDetailText(row)}</p>}
    </>
  );
}

function EventTimeline({ row }: { row: EventRow }) {
  const steps = row.details?.timeline || [
    {
      at: row.started_at,
      action: row.state === 'point' ? eventTitle(row) : 'Evento aberto',
      detail: row.subject,
    },
    ...(row.state === 'closed' && row.ended_at
      ? [{ at: row.ended_at, action: 'Evento encerrado' }]
      : []),
    ...(row.state === 'open' &&
    row.last_seen_at &&
    row.last_seen_at !== row.started_at
      ? [{ at: row.last_seen_at, action: 'Último registro' }]
      : []),
  ];
  return (
    <DataTable plain aria-label="Linha do tempo">
      <tbody>
        {steps.map((step) => (
          <tr key={step.at + step.action}>
            <td>{eventClock(step.at, row.state === 'point')}</td>
            <td>{step.action}</td>
            <td>{step.detail || '—'}</td>
          </tr>
        ))}
      </tbody>
    </DataTable>
  );
}

function EarlierEvents({ row }: { row: EventRow }) {
  const occurrences = row.earlier || [];
  return (
    <DataBlock
      title="Já aconteceu antes"
      source="últimos 30 dias"
      age="agora"
      data={
        occurrences.length
          ? {
              state: 'ready',
              content: (
                <DataTable plain aria-label="Já aconteceu antes">
                  <tbody>
                    {occurrences.map((item) => (
                      <tr key={item.started_at}>
                        <td>{formatDate(item.started_at)}</td>
                        <td>
                          {eventDetailText({
                            ...row,
                            before: item.before,
                            after: item.after,
                          })}
                        </td>
                        <td>
                          {item.ended_at &&
                            durationToRecovery(item.started_at, item.ended_at)}
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </DataTable>
              ),
            }
          : {
              state: 'empty',
              message: 'Primeira vez neste equipamento em 30 dias.',
            }
      }
    />
  );
}

function durationToRecovery(start: string, end: string) {
  return `voltou em ${formatDuration((Date.parse(end) - Date.parse(start)) / 1000)}`;
}

function eventClock(at: string, short = false) {
  return new Date(at).toLocaleTimeString('pt-BR', {
    hour: '2-digit',
    minute: '2-digit',
    ...(short ? {} : { second: '2-digit' }),
  });
}

function EventCause({ row }: { row: EventRow }) {
  const cause = row.details?.cause;
  return (
    <DataBlock
      title="Causa"
      source="coletor"
      age="agora"
      data={{
        state: 'ready',
        content: (
          <>
            <p>
              {cause ? (
                <>
                  <strong>{cause.label}.</strong> {cause.text}
                </>
              ) : (
                row.reason_text || 'Não encontrada'
              )}
            </p>
            {Boolean(cause?.checks?.length) && (
              <div className="event-cause-checks">
                <strong>O que conferir</strong>
                <ul>
                  {cause?.checks?.map((check) => (
                    <li key={check}>{check}</li>
                  ))}
                </ul>
              </div>
            )}
          </>
        ),
      }}
    />
  );
}

export function EventSheet({
  row,
  readStatus,
}: {
  row: EventRow;
  readStatus?: Parameters<typeof DataBlock>[0]['readStatus'];
}) {
  const ws = useWorkspace();
  return (
    <>
      <PageHeader
        title={
          <>
            {eventTitle(row)} <small className="muted">{row.subject}</small>
          </>
        }
      >
        <Button
          className="event-list-ask"
          onClick={() => ws?.openAI?.(eventAIScope(eventDestination(row)))}
        >
          Perguntar à IA
        </Button>
        <Button onClick={() => ws?.openRoute?.('eventos')}>
          Voltar para Eventos
        </Button>
      </PageHeader>
      <div className="event-sheet">
        <div className="event-sheet-column">
          <DataBlock
            title="O que aconteceu"
            source={eventSourceLabel(row.source)}
            age="agora"
            readStatus={readStatus}
            data={{ state: 'ready', content: <EventDetails row={row} /> }}
          />
          {(row.state !== 'point' || row.details?.cause || row.reason_text) && (
            <EventCause row={row} />
          )}
          <DataBlock
            title="Linha do tempo"
            source="coletor"
            age="agora"
            data={{ state: 'ready', content: <EventTimeline row={row} /> }}
          />
          {row.earlier && <EarlierEvents row={row} />}
        </div>
        <EventEvidenceColumn
          row={row}
          eventClock={eventClock}
          logUnavailable={eventLogUnavailable(row)}
        />
      </div>
    </>
  );
}
