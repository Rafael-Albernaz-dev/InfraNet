import { DataBlock } from '../../shared/ui/DataBlock';
import { useState } from 'react';
import type {
  CollectorReadHealth,
  NetworkServiceStatus,
} from '../../platform/wails/collector';
import { KeyValues } from '../../shared/ui/KeyValues';
import {
  formatSecondsBR,
  successRate,
  serverLines,
} from './collector-health-format';
import {
  formatNetworkServiceHealthRow,
  type NetworkServiceTone,
} from './network-service-model';
import { useCollectorHealth } from './use-collector-health';
import { useNetworkService } from './use-network-service';

function Panel(p: {
  label: string;
  value: number | string;
  lines: string[];
  tone?: NetworkServiceTone;
}) {
  return (
    <div className="q16">
      <span>{p.label}</span>
      <b className={p.tone && p.tone !== 'muted' ? 'st-' + p.tone : undefined}>
        {p.value}
      </b>
      <ul>
        {p.lines.map((line) => (
          <li key={line}>{line}</li>
        ))}
      </ul>
    </div>
  );
}

function HealthPanels({ health: h }: { health: CollectorReadHealth }) {
  const {
    ping_24h: ping,
    metric_24h: reads,
    explained_gaps: explained,
    server,
  } = h;
  const problems = h.failing_count + h.no_access_count + h.offline_count;
  const problemTone = problems ? 'aviso' : 'muted';
  const queue = ['aguardando agora'];
  if (h.slowest_ms > 0)
    queue.push(
      'Mais lenta: ' +
        formatSecondsBR(h.slowest_ms) +
        (h.slowest_device ? ' (' + h.slowest_device + ')' : ''),
    );
  return (
    <>
      <Panel
        label="Ping 24 h"
        value={successRate(ping.successes, ping.found)}
        lines={[
          ping.found - ping.successes + ' sem resposta',
          ping.gaps + ' sem amostra',
        ]}
      />
      <Panel
        label="Leituras 24 h"
        value={successRate(reads.successes, reads.expected)}
        lines={[
          reads.gaps + (reads.gaps === 1 ? ' lacuna' : ' lacunas'),
          explained + (explained === 1 ? ' explicada' : ' explicadas'),
          reads.gaps - explained + ' sem explicação',
        ]}
      />
      <Panel
        label="Com problema agora"
        tone={h.offline_count ? 'off' : problemTone}
        value={problems}
        lines={[
          h.failing_count + ' com falha repetida',
          h.no_access_count + ' sem acesso',
          h.offline_count + ' fora do ar',
        ]}
      />
      <Panel label="Fila de leitura" value={h.queue_pending} lines={queue} />
      <Panel
        label="Servidor"
        value={Math.round(Math.max(0, server.cpu_percent)) + ' %'}
        lines={serverLines(server)}
      />
    </>
  );
}

function GapReasons({ health }: { health: CollectorReadHealth }) {
  const r = health.gap_reasons;
  return (
    <details className="mot16">
      <summary>Motivos das lacunas ({health.metric_24h.gaps})</summary>
      {r ? (
        <KeyValues
          rows={[
            ['Coletor parado ou sem amostras na empresa', r.no_samples],
            ['Equipamento sem resposta', r.offline],
            ['Leitura falhando', r.read_failing],
            ['Sem motivo confirmado', r.unknown],
          ]}
        />
      ) : (
        'Motivos não disponíveis nesta leitura'
      )}
    </details>
  );
}

export function CollectorHealthCard(p: {
  selected: boolean;
  onOpenDetails?: () => void;
  initial?: CollectorReadHealth;
  initialNetworkService?: NetworkServiceStatus;
  initialNowMs?: number;
}) {
  const [container, setContainer] = useState<HTMLElement | null>(null);
  const { health, loading, error, retry, readStatus } = useCollectorHealth(
    p.selected,
    container,
    p.initial,
  );
  const ns = useNetworkService(
    p.selected,
    container,
    p.initialNetworkService,
    p.initialNowMs,
  );
  if (!p.selected) return null;
  const nsRow = formatNetworkServiceHealthRow(ns.status, ns.nowMs);
  const content = (
    <>
      <p className="muted">
        Se o coletor está conseguindo ler cada equipamento.
      </p>
      <div className="qs16">
        {health && <HealthPanels health={health} />}
        <Panel
          label="Serviço de Rede"
          value={nsRow.main}
          lines={nsRow.lines}
          tone={nsRow.tone}
        />
      </div>
      {health && <GapReasons health={health} />}
    </>
  );
  const unavailable = loading
    ? { state: 'loading' as const }
    : {
        state: 'failed' as const,
        reason: 'Não foi possível ler a saúde da coleta agora.',
        technical: error,
        retry,
        previous: content,
      };
  return (
    <DataBlock
      rootRef={setContainer}
      title="Saúde da coleta"
      source="coleta local"
      age="a cada 10 s"
      readStatus={readStatus}
      data={health ? { state: 'ready', content } : unavailable}
    />
  );
}
