import { useState, type ReactNode } from 'react';
import { useOwnerDocument } from '../../shared/hooks/use-owner-document';
import { useScreenRead } from '../../shared/hooks/use-screen-read';
import { Button } from '../../shared/ui/Button';
import { PPPReadingAge } from './ppp-reading-age';
import { formatInstantRate } from './live-rate-cache';
import type { PPReadRow } from '../../platform/wails/pppoe-types';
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
  formatLatency,
  formatMetric,
} from '../equipment/network-format';
import { pingError } from '../terminal/ping-errors';
import { SessionPing } from './session-ping';

const UNKNOWN = 'Não informado nesta leitura';
const NOT_COLLECTED = 'O app ainda não coleta este dado';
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
  profile: string,
  activation: string,
  deviceId: string,
  login: string,
) {
  const [doc, setRoot] = useOwnerDocument();
  const [historyState, setHistoryState] = useState<{
    key: string;
    rows: PPSessionHistory[];
    at?: string;
  }>();
  const key = JSON.stringify([profile, deviceId, login]);
  const scope = JSON.stringify([key, activation]);
  useScreenRead({
    doc,
    enabled: Boolean(profile && login),
    scope,
    cadence: 10000,
    read: async (current) => {
      const res = await pppoeAPI
        .history(profile, activation, deviceId, login, '', 7, '')
        .catch(() => undefined);
      if (
        current() &&
        res?.code === 'OK' &&
        res.profile_id === profile &&
        res.activation_id === activation
      )
        setHistoryState({ key, rows: res.data?.history || [] });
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

function qualityRows(
  history: PPSessionHistory[] | undefined,
  ping: ReactNode,
): InfoRows {
  const summary = history && summarizeDrops(history);
  return [
    ['Latência / perda (ping pelo concentrador)', ping],
    [
      'Quedas 24 h · 7 dias',
      summary ? `${summary.drops24h} · ${summary.drops7d}` : '—',
    ],
    ['Última queda', latestDropCell(history, summary?.latest)],
    ['Disponibilidade 7 dias', <FieldValue reason={NOT_COLLECTED} />],
  ];
}

function currentVelocity(session: PPRow, sample?: PPReadRow) {
  if (session.state === 'OFFLINE')
    return <FieldValue reason="Sessão OFFLINE" />;
  return `↓ ${formatInstantRate(sample?.download ?? session.download)} · ↑ ${formatInstantRate(sample?.upload ?? session.upload)}`;
}

export function SessionQualityBlock(p: {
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
}) {
  const { profile, activation, device, selected } = p;
  const { history, setRoot } = useSessionDropHistory(
    profile,
    activation,
    device.id,
    selected.login,
  );
  const isOffline = selected.state === 'OFFLINE';
  const sessionKey = JSON.stringify([
    device.id,
    selected.login,
    selected.session_id,
    selected.address,
  ]);
  const [ping, setPing] = useState<{ key: string; sample?: PingMeasurement }>();
  const sample =
    !isOffline && ping?.key === sessionKey ? ping.sample : undefined;
  const rows = qualityRows(
    history?.rows,
    pingQualityValue(sample, !isOffline && ping?.key === sessionKey),
  );
  if (p.overview)
    rows.unshift(['Velocidade', currentVelocity(selected, p.overview.sample)]);
  return (
    <DataBlock
      rootRef={setRoot}
      title={p.overview ? 'Agora' : 'Quedas e disponibilidade'}
      actions={
        p.overview && (
          <>
            <Button onClick={p.overview.onTraffic}>Ver tráfego</Button>
            <Button onClick={p.overview.onConnections}>Ver conexões</Button>
          </>
        )
      }
      source="coleta local"
      age={<PPPReadingAge at={history?.at} />}
      data={{
        state: 'ready',
        content: (
          <>
            <KeyValues rows={rows} />
            <div className="actions">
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
                onMeasurement={(value) =>
                  setPing({ key: sessionKey, sample: value })
                }
                observation={p.observation}
                row={selected.row_id}
                blocked={p.disabled || isOffline}
                offline={isOffline}
                compact
                triggerLabel="Ping pelo concentrador"
              />
            </div>
            {isOffline && <p className="muted">Sem leitura: sessão OFFLINE</p>}
          </>
        ),
      }}
    />
  );
}
