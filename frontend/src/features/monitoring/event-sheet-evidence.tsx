import type { EventRow } from '../../platform/wails/events';
import { Button } from '../../shared/ui/Button';
import { DataBlock } from '../../shared/ui/DataBlock';
import { DataTable } from '../../shared/ui/DataTable';
import { DeviceLink, SessionLink } from '../../shared/ui/ResourceLink';
import { useWorkspace } from '../../shared/workspace-context';
import { eventRoute } from '../../shared/event-navigation';
import { eventDestination } from './event-actions';
import { eventSourceLabel } from './events-format';

function EventChanges({ row }: { row: EventRow }) {
  const item = row.subject_kind === 'port' ? 'Velocidade' : 'Valor';
  const changes =
    row.changes ||
    (row.before || row.after
      ? [{ item, before: row.before, after: row.after }]
      : []);
  if (!changes.length) return null;
  return (
    <DataBlock
      title="Antes e depois"
      source="leitura do equipamento"
      age={new Date(row.started_at).toLocaleTimeString('pt-BR')}
      data={{
        state: 'ready',
        content: (
          <DataTable plain aria-label="Antes e depois">
            <thead>
              <tr>
                <th>Item</th>
                <th>Antes</th>
                <th>Depois</th>
              </tr>
            </thead>
            <tbody>
              {changes.map((change) => (
                <tr key={change.item}>
                  <td>{change.item}</td>
                  <td>{change.before || '—'}</td>
                  <td>
                    {change.before === change.after ? (
                      change.after || '—'
                    ) : (
                      <strong>{change.after || '—'}</strong>
                    )}
                  </td>
                </tr>
              ))}
            </tbody>
          </DataTable>
        ),
      }}
    />
  );
}

function EventAffectedClients({ row }: { row: EventRow }) {
  const ws = useWorkspace();
  if (row.clients == null) return null;
  const samples = row.details?.client_samples || [];
  const certainty =
    row.clients_basis === 'confirmed' ? 'Confirmado' : 'Estimado';
  return (
    <DataBlock
      title="Clientes afetados"
      source="concentrador e AP"
      age="a cada 10 s"
      data={{
        state: 'ready',
        content: (
          <>
            <p>
              <strong>{row.clients}</strong> · {certainty}
              {row.details?.clients_note && `. ${row.details.clients_note}`}
            </p>
            {samples.length > 0 && (
              <DataTable plain aria-label="Clientes afetados">
                <thead>
                  <tr>
                    <th>Login</th>
                    <th>Agora</th>
                    <th>AP</th>
                  </tr>
                </thead>
                <tbody>
                  {samples.map((client) => (
                    <tr key={client.login}>
                      <td>
                        <SessionLink
                          session={{
                            login: client.login,
                            ip: '',
                            concentratorId: row.device_id,
                          }}
                        />
                      </td>
                      <td>
                        <span
                          className={
                            client.status === 'ONLINE' ? 'st-on' : undefined
                          }
                        >
                          {client.status}
                        </span>
                      </td>
                      <td>
                        <DeviceLink as="link" id={client.ap} name={client.ap} />
                      </td>
                    </tr>
                  ))}
                </tbody>
              </DataTable>
            )}
            {samples.length > 0 && row.clients > samples.length && (
              <p>
                <Button onClick={() => ws?.openRoute?.('ppp/sessoes')}>
                  Ver os {row.clients} em Sessões PPPoE
                </Button>
              </p>
            )}
          </>
        ),
      }}
    />
  );
}

type EvidenceProps = {
  row: EventRow;
  eventClock: (at: string, short?: boolean) => string;
  logUnavailable: string;
};

function EventEvidence({ row, eventClock, logUnavailable }: EvidenceProps) {
  const ws = useWorkspace();
  if (!row.evidence?.length) return null;
  return (
    <DataBlock
      title="Provas"
      source="guardadas com o evento"
      age="1 ano"
      data={{
        state: 'ready',
        content: (
          <>
            <div className="rolavel">
              <DataTable plain aria-label="Provas">
                <thead>
                  <tr>
                    <th>Hora</th>
                    <th>Fonte</th>
                    <th>O que foi lido</th>
                  </tr>
                </thead>
                <tbody>
                  {row.evidence.map((proof) => (
                    <tr
                      key={JSON.stringify([
                        proof.at,
                        proof.source,
                        proof.summary,
                      ])}
                    >
                      <td>{eventClock(proof.at, row.state === 'point')}</td>
                      <td>{eventSourceLabel(proof.source)}</td>
                      <td className="mono">{proof.summary}</td>
                    </tr>
                  ))}
                </tbody>
              </DataTable>
            </div>
            {row.log_available && (
              <p>
                <Button
                  disabled={Boolean(logUnavailable)}
                  title={logUnavailable || undefined}
                  onClick={() =>
                    ws?.openRoute?.(
                      eventRoute({ ...eventDestination(row), log: true }),
                    )
                  }
                >
                  Ver o log neste horário
                </Button>
              </p>
            )}
          </>
        ),
      }}
    />
  );
}

export function EventEvidenceColumn(p: EvidenceProps) {
  return (
    <div className="event-sheet-column">
      <EventChanges row={p.row} />
      <EventAffectedClients row={p.row} />
      <EventEvidence {...p} />
    </div>
  );
}
