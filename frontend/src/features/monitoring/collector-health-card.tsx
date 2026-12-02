import { useState } from 'react';
import type { CollectorReadHealth } from '../../platform/wails/collector';
import { Button } from '../../shared/ui/Button';
import { KeyValues } from '../../shared/ui/KeyValues';
import {
  formatLast24hLine,
  formatQueueLine,
  formatServerLine,
} from './collector-health-format';
import { useCollectorHealth } from './use-collector-health';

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
  onOpenDetails: () => void;
  initial?: CollectorReadHealth;
}) {
  const [container, setContainer] = useState<HTMLElement | null>(null);
  const { health, loading, error } = useCollectorHealth(
    p.selected,
    container,
    p.initial,
  );
  if (!p.selected) return null;
  const rows: [string, React.ReactNode][] = health
    ? [
        ['Últimas 24 h', formatLast24hLine(health)],
        ['Com problema agora', <ProblemSummary key="p" health={health} />],
        ['Fila de leitura', formatQueueLine(health)],
        ['Servidor', formatServerLine(health.server)],
      ]
    : [
        ['Últimas 24 h', emptyStatusText(loading, error)],
        ['Com problema agora', '—'],
        ['Fila de leitura', '—'],
        ['Servidor', '—'],
      ];
  return (
    <section
      ref={setContainer}
      className="card collector-settings"
      aria-label="Saúde da coleta"
    >
      <h2>Saúde da coleta</h2>
      <p className="muted">
        Se o coletor está conseguindo ler cada equipamento. Atualiza sozinho a
        cada 10 s.
      </p>
      <KeyValues rows={rows} />
      <div className="actions">
        <Button onClick={p.onOpenDetails}>Ver por equipamento</Button>
      </div>
    </section>
  );
}
