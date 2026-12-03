import { useState } from 'react';
import type {
  NetworkServiceRecentCall,
  NetworkServiceStatus,
} from '../../platform/wails/collector';
import { Button } from '../../shared/ui/Button';
import { DataBlock } from '../../shared/ui/DataBlock';
import { DataTable } from '../../shared/ui/DataTable';
import { KeyValues } from '../../shared/ui/KeyValues';
import { useCollector } from '../access/collector/collector-context';
import { useCollectorJourney } from '../access/collector/collector-journey-context';
import {
  classifyNetworkServiceState,
  formatLastSentSummary,
  formatLinkedSummary,
  formatNetworkServiceSituation,
  formatQueueSummary,
  formatRecentCall,
  type NetworkServiceTone,
} from './network-service-model';
import {
  NetworkServiceLinkDialog,
  NetworkServiceUnlinkDialog,
} from './network-service-dialogs';
import { useNetworkService } from './use-network-service';

const INTRO =
  'Envia ao Serviço de Rede (sistema web), por conexão de saída e assinada, ' +
  'os dados desta empresa. A queda de um cliente chega lá em até 10 s. Atualiza sozinho.';

const PC_INTRO =
  'Envia ao Serviço de Rede (sistema web) os dados desta empresa, o tempo todo. ' +
  'Quem envia é o coletor em servidor, que fica ligado 24 h; este computador não envia.';

function toneClass(tone: NetworkServiceTone): string {
  if (tone === 'on') return 'st-on';
  if (tone === 'aviso') return 'st-aviso';
  if (tone === 'off') return 'st-off';
  return 'muted';
}

function StatusSpan(p: {
  tone: NetworkServiceTone;
  main: string;
  detail: string;
}) {
  return (
    <>
      <span className={toneClass(p.tone)}>{p.main}</span>
      {p.detail ? ` · ${p.detail}` : ''}
    </>
  );
}

function WhatGoesCard() {
  return (
    <section
      className="card network-service-card"
      aria-label="O que vai e o que nunca vai"
    >
      <h2>O que vai e o que nunca vai</h2>
      <div className="network-service-columns">
        <div>
          <b>Vai</b>
          <ul>
            <li>
              Sessões dos clientes: login, IP, MAC que discou, MAC da CPE, AP,
              sinal e estado (a cada 2 min)
            </li>
            <li>Quedas e voltas de sessão, com o motivo, em até 10 s</li>
            <li>
              Equipamentos: nome, tipo, modelo, firmware, grupo, IP de gerência
              e estado
            </li>
            <li>Grupos e ligações (CPE → AP → concentrador)</li>
            <li>Eventos dos últimos 7 dias</li>
          </ul>
        </div>
        <div>
          <b>Nunca vai</b>
          <ul>
            <li>Senhas e credenciais dos equipamentos</li>
            <li>A chave do coletor</li>
            <li>Porta de gerência e identidade SSH</li>
            <li>Observações</li>
          </ul>
          <p className="muted">
            Cada empresa deste coletor se vincula separada, com a sua chave.
          </p>
        </div>
      </div>
    </section>
  );
}

function LocalModeCard(p: { onMigrate?: () => void }) {
  return (
    <section className="card network-service-card" aria-label="Serviço de Rede">
      <h2>Serviço de Rede</h2>
      <p className="muted">{PC_INTRO}</p>
      <KeyValues
        rows={[
          [
            'Situação',
            <>
              <span className="muted">Indisponível</span> · esta empresa é
              coletada neste computador
            </>,
          ],
        ]}
      />
      <div className="actions">
        <Button kind="primary" onClick={p.onMigrate}>
          Levar para um servidor
        </Button>
      </div>
      <p className="muted">
        Depois de levar a empresa para o coletor, volte aqui para vincular com o
        convite gerado no Serviço de Rede.
      </p>
    </section>
  );
}

function RecentCallsTable({ calls }: { calls: NetworkServiceRecentCall[] }) {
  const formatted = calls.map((call, idx) => ({
    id: `${call.at}-${idx}`,
    row: formatRecentCall(call),
  }));
  return (
    <>
      <h3>Últimas chamadas</h3>
      <p className="muted">
        As 20 mais recentes, guardadas no coletor até ele reiniciar.
      </p>
      <DataTable
        tableId="rede129"
        aria-label="Últimas chamadas"
        className="compact"
        defaultColumns={['what', 'items', 'result', 'duration']}
        emptyMessage={() => 'Nenhuma chamada registrada ainda'}
      >
        <thead>
          <tr>
            <th data-column="time" data-fixed="true">
              Hora
            </th>
            <th data-column="what">O que foi</th>
            <th data-column="items">Itens</th>
            <th data-column="result">Resultado</th>
            <th data-column="duration">Tempo</th>
          </tr>
        </thead>
        <tbody>
          {formatted.map(({ id, row }) => (
            <tr key={id} data-row-id={id}>
              <td>{row.time}</td>
              <td>{row.what}</td>
              <td>{row.items}</td>
              <td>
                <span className={toneClass(row.resultTone)}>
                  {row.resultText}
                </span>
              </td>
              <td>{row.duration}</td>
            </tr>
          ))}
        </tbody>
      </DataTable>
    </>
  );
}

function StaleCollectorNotice(p: {
  error: string;
  errorSince: number | null;
  nowMs: number;
}) {
  if (!p.error || p.errorSince === null) return null;
  const secs = Math.max(0, Math.floor((p.nowMs - p.errorSince) / 1000));
  return (
    <p className="st-aviso" role="status">
      Coletor sem resposta há {secs} s
    </p>
  );
}

function unlinkedStatusLabel(linking: boolean, loading: boolean): string {
  if (linking) return 'Vinculando…';
  if (loading) return 'Carregando…';
  return 'Não vinculada';
}

function UnlinkedCard(p: {
  loading: boolean;
  linking: boolean;
  technician: boolean;
  error: string;
  errorSince: number | null;
  nowMs: number;
  onLink: () => void;
}) {
  const label = unlinkedStatusLabel(p.linking, p.loading);
  return (
    <section className="card network-service-card" aria-label="Serviço de Rede">
      <h2>Serviço de Rede</h2>
      <p className="muted">{INTRO}</p>
      <StaleCollectorNotice
        error={p.error}
        errorSince={p.errorSince}
        nowMs={p.nowMs}
      />
      <KeyValues
        rows={[
          [
            'Situação',
            <span key="sit" className="muted">
              {label}
            </span>,
          ],
        ]}
      />
      {!p.linking && (
        <div className="actions">
          {p.technician ? (
            <span className="muted">Só o Administrador vincula.</span>
          ) : (
            <Button kind="primary" onClick={p.onLink}>
              Vincular ao Serviço de Rede
            </Button>
          )}
        </div>
      )}
    </section>
  );
}

function LinkedCard(p: {
  status: NetworkServiceStatus;
  nowMs: number;
  technician: boolean;
  error: string;
  errorSince: number | null;
  onLink: () => void;
  onUnlink: () => void;
}) {
  const sit = formatNetworkServiceSituation(p.status, p.nowMs);
  const revoked = classifyNetworkServiceState(p.status) === 'revoked';
  return (
    <section className="card network-service-card" aria-label="Serviço de Rede">
      <h2>Serviço de Rede</h2>
      <p className="muted">{INTRO}</p>
      <StaleCollectorNotice
        error={p.error}
        errorSince={p.errorSince}
        nowMs={p.nowMs}
      />
      <KeyValues
        rows={[
          [
            'Situação',
            <StatusSpan
              key="sit"
              tone={sit.tone}
              main={sit.main}
              detail={sit.detail}
            />,
          ],
          ['Conta', p.status.account_name || '—'],
          ['Endereço', p.status.endpoint || '—'],
          ['Vinculada em', formatLinkedSummary(p.status)],
          ['Último envio', formatLastSentSummary(p.status)],
          ['Fila', formatQueueSummary(p.status)],
        ]}
      />
      {!p.technician && (
        <div className="actions">
          {revoked && (
            <Button kind="primary" onClick={p.onLink}>
              Vincular de novo
            </Button>
          )}
          <Button onClick={p.onUnlink}>Desvincular</Button>
        </div>
      )}
      <RecentCallsTable calls={p.status.recent_calls || []} />
    </section>
  );
}

function NetworkServiceBody(p: {
  ns: ReturnType<typeof useNetworkService>;
  linking: boolean;
  technician: boolean;
  onLink: () => void;
  onUnlink: () => void;
}) {
  const { ns } = p;
  if (!ns.status && ns.error && !p.linking) {
    return (
      <DataBlock
        title="Serviço de Rede"
        source="coletor"
        data={{
          state: 'failed',
          reason:
            'Não foi possível falar com o coletor agora. Nova tentativa automática a cada 10 s.',
          technical: ns.error,
          retry: () => void ns.refresh(),
        }}
      />
    );
  }
  if (ns.status?.linked) {
    return (
      <LinkedCard
        status={ns.status}
        nowMs={ns.nowMs}
        technician={p.technician}
        error={ns.error}
        errorSince={ns.errorSince}
        onLink={p.onLink}
        onUnlink={p.onUnlink}
      />
    );
  }
  return (
    <UnlinkedCard
      loading={ns.loading}
      linking={p.linking}
      technician={p.technician}
      error={ns.error}
      errorSince={ns.errorSince}
      nowMs={ns.nowMs}
      onLink={p.onLink}
    />
  );
}

export function NetworkServiceTab(p: {
  initial?: NetworkServiceStatus;
  initialNowMs?: number;
  initialDialog?: 'link' | 'unlink';
  initialLinkError?: string;
  initialLinkEndpoint?: string;
}) {
  const { status: collector, technician } = useCollector();
  const journey = useCollectorJourney();
  const [container, setContainer] = useState<HTMLDivElement | null>(null);
  const [dialog, setDialog] = useState<'link' | 'unlink' | null>(
    p.initialDialog ?? null,
  );
  const [linkingAt, setLinkingAt] = useState<number | null>(null);
  const ns = useNetworkService(
    collector.selected,
    container,
    p.initial,
    p.initialNowMs,
  );
  const linking =
    linkingAt !== null && !ns.status?.linked && ns.lastSuccessAt <= linkingAt;

  if (!collector.selected) {
    return (
      <div ref={setContainer}>
        <LocalModeCard onMigrate={() => journey?.open('migrate')} />
        <WhatGoesCard />
      </div>
    );
  }

  return (
    <div ref={setContainer}>
      <NetworkServiceBody
        ns={ns}
        linking={linking}
        technician={technician}
        onLink={() => setDialog('link')}
        onUnlink={() => setDialog('unlink')}
      />
      <WhatGoesCard />
      {dialog === 'link' && (
        <NetworkServiceLinkDialog
          initialEndpoint={p.initialLinkEndpoint ?? ns.status?.endpoint}
          initialError={p.initialLinkError}
          onClose={() => setDialog(null)}
          onLinked={(next) => {
            setLinkingAt(null);
            ns.setStatus(next);
            setDialog(null);
            void ns.refresh();
          }}
          onLinking={() => {
            setLinkingAt(Date.now());
            setDialog(null);
          }}
        />
      )}
      {dialog === 'unlink' && (
        <NetworkServiceUnlinkDialog
          onClose={() => setDialog(null)}
          onUnlinked={() => {
            setLinkingAt(null);
            ns.setStatus({
              linked: false,
              state: 'NAO_VINCULADO',
              queue_size: 0,
            });
            setDialog(null);
          }}
        />
      )}
    </div>
  );
}
