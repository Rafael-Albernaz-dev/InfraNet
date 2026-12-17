import { useState, type ReactNode } from 'react';
import { useOwnerDocument } from '../../shared/hooks/use-owner-document';
import { useScreenRead } from '../../shared/hooks/use-screen-read';
import { Button } from '../../shared/ui/Button';
import { PPPReadingAge } from './ppp-reading-age';
import { formatInstantRate } from './live-rate-cache';
import type {
  PPReadRow,
  PPSessionAvailability,
} from '../../platform/wails/pppoe-types';
import {
  pppoeAPI,
  type PPSessionHistory,
  type PPRow,
} from '../../platform/wails/presentation';
import type { PingMeasurement } from '../../platform/wails/console';
import { DataBlock } from '../../shared/ui/DataBlock';
import { KeyValues } from '../../shared/ui/KeyValues';
import { FieldValue } from '../../shared/format/field-value';
import type { Device } from '../equipment/equipment-api';
import {
  formatDate,
  formatDuration,
  formatLatency,
  formatMetric,
} from '../equipment/network-format';
import { pingError } from '../terminal/ping-errors';
import { SessionPing } from './session-ping';
import { connectionStats } from './session-connection-stats';
import { formatSessionAvailability } from './session-availability';

const UNKNOWN = 'Não informado nesta leitura';
type InfoRows = [string, ReactNode][];

function summarizeDrops(rows: PPSessionHistory[]) {
  const now = Date.now();
  const dayMs = 24 * 60 * 60 * 1000;
  const drops = rows.filter(
    (r) => r.kind !== 'gap' && Boolean(r.disconnected_at),
  );
  const drops24h = drops.filter((r) => {
    const t = Date.parse(r.disconnected_at);
    return Number.isFinite(t) && now - t <= dayMs;
  }).length;
  return { drops24h, drops7d: drops.length, latest: drops[0] };
}

function latestDropCell(
  loaded: PPSessionHistory[] | undefined,
  latest: PPSessionHistory | undefined,
): ReactNode {
  if (!loaded) return 'Carregando…';
  if (!latest) return <FieldValue reason="Nenhuma queda nos últimos 7 dias" />;
  return `${formatDate(latest.disconnected_at)} · ${latest.reason || UNKNOWN}`;
}

function useSessionDropHistory(
  input: {
    profile: string;
    activation: string;
    device: Device;
    selected: PPRow;
  },
  days: number,
) {
  const { profile, activation, device, selected } = input;
  const deviceId = device.id;
  const login = selected.login;
  const [doc, setRoot] = useOwnerDocument();
  const [historyState, setHistoryState] = useState<{
    key: string;
    rows: PPSessionHistory[];
    availability?: PPSessionAvailability;
    at?: string;
  }>();
  const key = JSON.stringify([profile, deviceId, login, days]);
  const scope = JSON.stringify([key, activation]);
  useScreenRead({
    doc,
    enabled: Boolean(profile && login),
    scope,
    cadence: 10000,
    read: async (current) => {
      const rows: PPSessionHistory[] = [];
      const visited = new Set<string>();
      let cursor = '';
      let availability: PPSessionAvailability | undefined;
      while (current() && !visited.has(cursor)) {
        visited.add(cursor);
        const res = await pppoeAPI
          .history(profile, activation, deviceId, login, '', days, cursor)
          .catch(() => undefined);
        if (
          !current() ||
          res?.code !== 'OK' ||
          res.profile_id !== profile ||
          res.activation_id !== activation
        )
          return;
        rows.push(...(res.data?.history || []));
        availability ??= res.data?.availability;
        cursor = res.data?.next_cursor || '';
        if (!cursor) {
          setHistoryState({
            key,
            rows,
            availability,
            at: new Date().toISOString(),
          });
          return;
        }
      }
    },
  });
  return {
    history: historyState?.key === key ? historyState : undefined,
    setRoot,
  };
}

function pingQualityValue(
  sample: PingMeasurement | undefined,
  requested: boolean,
) {
  if (sample?.code) return pingError(sample.code);
  if (sample)
    return `${formatLatency(sample.average_ns)} · ${formatMetric(sample.loss_percent, '%')}`;
  if (requested) return 'Aguardando resposta do ping…';
  return <FieldValue reason="Nenhum ping nesta sessão" />;
}

function availabilityValue(availability?: PPSessionAvailability) {
  return (
    <>
      <FieldValue {...formatSessionAvailability(availability?.days_7)} />
      {' · '}
      <FieldValue {...formatSessionAvailability(availability?.days_30)} />
    </>
  );
}

function qualityRows(
  history: PPSessionHistory[] | undefined,
  ping: ReactNode,
  compact: boolean,
  availability?: PPSessionAvailability,
): InfoRows {
  if (compact) {
    const summary = history && connectionStats(history, Date.now());
    return [
      [
        'Quedas 24 h · 7 d · 30 d',
        summary?.counts.join(' · ') || (
          <FieldValue reason="Histórico ainda indisponível" />
        ),
      ],
      ['Disponibilidade 7 d · 30 d', availabilityValue(availability)],
      [
        'Motivo mais comum (30 d)',
        summary?.cause ? (
          `${summary.cause[0]} · ${summary.cause[1]} de ${summary.counts[2]}`
        ) : (
          <FieldValue reason="Sem motivo registrado no período" />
        ),
      ],
      [
        'Maior tempo fora (30 d)',
        summary?.longest == null ? (
          <FieldValue reason="Sem intervalo de reconexão observado" />
        ) : (
          `${formatDuration(summary.longest.seconds)} · ${formatDate(summary.longest.at)}`
        ),
      ],
    ];
  }
  const summary = history && summarizeDrops(history);
  return [
    ['Latência / perda (ping pelo concentrador)', ping],
    [
      'Quedas 24 h · 7 dias',
      summary ? `${summary.drops24h} · ${summary.drops7d}` : '—',
    ],
    ['Última queda', latestDropCell(history, summary?.latest)],
    [
      'Disponibilidade 7 dias',
      <FieldValue {...formatSessionAvailability(availability?.days_7)} />,
    ],
  ];
}

function currentVelocity(session: PPRow, sample?: PPReadRow) {
  if (session.state === 'OFFLINE')
    return <FieldValue reason="Sessão OFFLINE" />;
  return `↓ ${formatInstantRate(sample?.download ?? session.download)} · ↑ ${formatInstantRate(sample?.upload ?? session.upload)}`;
}

type SessionQualityProps = {
  profile: string;
  activation: string;
  device: Device;
  observation: string;
  selected: PPRow;
  disabled: boolean;
  beforePing?: () => Promise<void>;
  afterPing?: () => void;
  overview?: {
    sample?: PPReadRow;
    onTraffic: () => void;
    onConnections: () => void;
  };
};

function useSummaryPing(p: SessionQualityProps, isOffline: boolean) {
  const { profile, activation, device, selected } = p;
  const sessionKey = JSON.stringify([
    device.id,
    selected.login,
    selected.session_id,
    selected.address,
  ]);
  const [ping, setPing] = useState<{ key: string; sample?: PingMeasurement }>();
  const requested = !isOffline && ping?.key === sessionKey;
  const value = pingQualityValue(
    requested ? ping?.sample : undefined,
    requested,
  );
  const pingAction = (
    <SessionPing
      key={p.observation + '|' + selected.row_id}
      profile={profile}
      activation={activation}
      device={device}
      address={selected.address}
      onStart={() => setPing({ key: sessionKey })}
      beforeOpen={p.beforePing}
      afterClose={() => {
        p.afterPing?.();
        setPing((last) =>
          last?.key === sessionKey && !last.sample
            ? {
                key: sessionKey,
                sample: {
                  version: 0,
                  code: 'PING_NO_SAMPLES',
                  loss_percent: 0,
                },
              }
            : last,
        );
      }}
      onMeasurement={(value) => setPing({ key: sessionKey, sample: value })}
      observation={p.observation}
      row={selected.row_id}
      blocked={p.disabled || isOffline}
      offline={isOffline}
      compact
      triggerLabel="Ping pelo concentrador"
    />
  );
  return { requested, value, action: isOffline ? null : pingAction };
}

export function SessionQualityBlock(p: SessionQualityProps) {
  const { selected, overview } = p;
  const { history, setRoot } = useSessionDropHistory(p, overview ? 7 : 30);
  const isOffline = selected.state === 'OFFLINE';
  const ping = useSummaryPing(p, isOffline);
  const rows = qualityRows(
    history?.rows,
    ping.value,
    !overview,
    history?.availability,
  );
  if (overview)
    rows.unshift(['Velocidade', currentVelocity(selected, overview.sample)]);

  return (
    <DataBlock
      rootRef={setRoot}
      className={overview ? 'session-now' : undefined}
      title={overview ? 'Agora' : 'Quedas e disponibilidade'}
      actions={
        <>
          {overview && (
            <Button onClick={overview.onTraffic}>Ver tráfego</Button>
          )}
          {overview && (
            <Button onClick={overview.onConnections}>Ver histórico</Button>
          )}
          {overview && ping.action}
        </>
      }
      source="coleta local"
      age={<PPPReadingAge at={history?.at} />}
      data={{
        state: 'ready',
        content: (
          <>
            <KeyValues rows={rows} compact={!overview} />
            {isOffline && (
              <p role="status" className="muted">
                Sem leitura: sessão OFFLINE
              </p>
            )}
          </>
        ),
      }}
    />
  );
}
