import { useState } from 'react';
import { eventsAPI, type EventRow } from '../../platform/wails/presentation';
import { useScreenRead } from '../../shared/hooks/use-screen-read';
import type { EventDestination } from '../../shared/event-navigation';
import { useWorkspace } from '../../shared/workspace-context';
import { DataBlock, type DataState } from '../../shared/ui/DataBlock';
import { PageHeader } from '../../shared/ui/PageHeader';
import { Button } from '../../shared/ui/Button';
import { EventSheet } from '../../features/monitoring/event-sheet';
import { EventLog } from '../../features/monitoring/event-log';

type EventPageProps = {
  profile: string;
  activation: string;
  connected: boolean;
  target: EventDestination;
  embeddedLog?: boolean;
};

function useEventRecord(p: EventPageProps, doc?: Document) {
  const [result, setResult] = useState<{
    scope: string;
    row?: EventRow;
    code: string;
  }>();
  const scope = JSON.stringify([p.profile, p.activation, p.target.id]);
  const current = result?.scope === scope ? result : undefined;
  const readStatus = useScreenRead({
    doc,
    enabled: Boolean(p.profile && p.target.id),
    scope,
    cadence: p.connected && current?.row?.state === 'open' ? 10_000 : 0,
    read: async (isCurrent) => {
      const res = await eventsAPI
        .list(p.profile, p.activation, { event_id: p.target.id, limit: 1 })
        .catch(() => ({
          code: 'SERVICE_UNAVAILABLE' as const,
          data: undefined,
        }));
      if (isCurrent())
        setResult({ scope, code: res.code, row: res.data?.rows[0] });
    },
  });
  return { ...current, readStatus };
}

export function EventDetailPage(p: EventPageProps) {
  const [surface, setSurface] = useState<HTMLDivElement | null>(null);
  const data = useEventRecord(p, surface?.ownerDocument);
  return (
    <div
      ref={setSurface}
      className={p.embeddedLog ? 'event-log-context' : undefined}
    >
      <EventDetailContent {...p} data={data} />
    </div>
  );
}

function EventDetailContent(
  p: EventPageProps & { data: ReturnType<typeof useEventRecord> },
) {
  const { data } = p;
  const ws = useWorkspace();
  if (data.row) {
    return p.target.log ? (
      <EventLog
        profile={p.profile}
        activation={p.activation}
        row={data.row}
        connected={p.connected}
        embedded={p.embeddedLog}
      />
    ) : (
      <EventSheet row={data.row} readStatus={data.readStatus} />
    );
  }
  let state: DataState = { state: 'loading' };
  if (data.code === 'OK')
    state = { state: 'empty', message: 'Evento indisponível no histórico.' };
  else if (data.code)
    state = {
      state: 'failed',
      reason: 'Não foi possível carregar o evento.',
      technical: data.code,
      retry: data.readStatus.retry,
    };
  return (
    <>
      {!p.embeddedLog && (
        <PageHeader title={p.target.label}>
          <Button onClick={() => ws?.openRoute?.('eventos')}>
            Voltar para Eventos
          </Button>
        </PageHeader>
      )}
      <DataBlock
        title={p.embeddedLog ? 'Log do equipamento' : 'O que aconteceu'}
        source="coleta local"
        data={state}
        readStatus={data.readStatus}
      />
    </>
  );
}
