import { DataBlock } from '../../shared/ui/DataBlock';
import { useState } from 'react';
import type {
  CollectorReadHealth,
  NetworkServiceStatus,
} from '../../platform/wails/collector';
import { KeyValues } from '../../shared/ui/KeyValues';
import {
  formatLast24hLine,
  formatGapReasons,
  formatQueueLine,
  formatServerLine,
} from './collector-health-format';
import {
  formatNetworkServiceHealthRow,
  type NetworkServiceTone,
} from './network-service-model';
import { useCollectorHealth } from './use-collector-health';
import { useNetworkService } from './use-network-service';

function toneClass(tone: NetworkServiceTone): string {
  if (tone === 'on') return 'st-on';
  if (tone === 'aviso') return 'st-aviso';
  if (tone === 'off') return 'st-off';
  return 'muted';
}

function ProblemSummary({ health }: { health: CollectorReadHealth }) {
  const failing =
    health.failing_count > 0 ? (
      <span className="st-aviso">
        {health.failing_count} com falha repetida
      </span>
    ) : (
      '0 com falha repetida'
    );
  return (
    <>
      {failing} · {health.no_access_count} sem acesso · {health.offline_count}{' '}
      fora do ar
    </>
  );
}

function emptyStatusText(loading: boolean, error: string): string {
  if (loading) return 'Carregando…';
  if (error) return 'Indisponível no momento';
  return '—';
}

export function CollectorHealthCard(p: {
  selected: boolean;
  onOpenDetails?: () => void;
  initial?: CollectorReadHealth;
  initialNetworkService?: NetworkServiceStatus;
  initialNowMs?: number;
}) {
  const [container, setContainer] = useState<HTMLElement | null>(null);
  const { health, loading, error } = useCollectorHealth(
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
  const nsNode = (
    <>
      <span className={toneClass(nsRow.tone)}>{nsRow.main}</span>
      {nsRow.detail ? ` · ${nsRow.detail}` : ''}
    </>
  );
  const rows: [string, React.ReactNode][] = health
    ? [
        [
          'Últimas 24 h',
          <details>
            <summary title="Ping mostra respostas por sonda registrada. Leituras mostra sucessos por intervalo previsto.">
              {formatLast24hLine(health)} · Motivos das lacunas
            </summary>
            <span>{formatGapReasons(health)}</span>
          </details>,
        ],
        ['Com problema agora', <ProblemSummary key="p" health={health} />],
        ['Fila de leitura', formatQueueLine(health)],
        ['Servidor', formatServerLine(health.server)],
        ['Serviço de Rede', nsNode],
      ]
    : [
        ['Últimas 24 h', emptyStatusText(loading, error)],
        ['Com problema agora', '—'],
        ['Fila de leitura', '—'],
        ['Servidor', '—'],
        ['Serviço de Rede', nsNode],
      ];
  return (
    <DataBlock
      rootRef={setContainer}
      title="Saúde da coleta"
      source="coleta local"
      note="O ping considera só as sondas registradas nos equipamentos. Atualização a cada 10 s."
      data={{ state: 'ready', content: <KeyValues rows={rows} /> }}
    />
  );
}
