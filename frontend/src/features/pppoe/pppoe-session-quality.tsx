import { useEffect, useState, type ReactNode } from 'react';
import {
  pppoeAPI,
  type PPSessionHistory,
  type PPRow,
} from '../../platform/wails/presentation';
import type { PingMeasurement } from '../../platform/wails/console';
import { Button } from '../../shared/ui/Button';
import { DataBlock } from '../../shared/ui/DataBlock';
import { KeyValues } from '../../shared/ui/KeyValues';
import { FieldValue } from '../../shared/format/field-value';
import type { Device } from '../equipment/equipment-api';
import { readingAge } from '../equipment/equipment-reading-format';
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
): { rows?: PPSessionHistory[]; at?: string } | undefined {
  const [historyState, setHistoryState] = useState<{
    key: string;
    rows?: PPSessionHistory[];
    at?: string;
  }>();
  const key = `${profile}|${activation}|${deviceId}|${login}`;
  useEffect(() => {
    let alive = true;
    void Promise.resolve()
      .then(() =>
        pppoeAPI.history(profile, activation, deviceId, login, '', 7, ''),
      )
      .then((res) => {
        if (!alive || !res) return;
        if (
          res.code === 'OK' &&
          res.profile_id === profile &&
          res.activation_id === activation
        ) {
          const data = res.data as
            (NonNullable<typeof res.data> & { at?: string }) | undefined;
          setHistoryState({
            key,
            rows: data?.history || [],
            at: typeof data?.at === 'string' ? data.at : undefined,
          });
        }
      })
      .catch(() => {
        // Keep quality block usable even if history fetch fails.
      });
    return () => {
      alive = false;
    };
  }, [profile, activation, deviceId, login, key]);
  return historyState?.key === key ? historyState : undefined;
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

export function SessionQualityBlock(p: {
  profile: string;
  activation: string;
  device: Device;
  observation: string;
  selected: PPRow;
  disabled: boolean;
  onHistory: () => void;
  beforePing?: () => Promise<void>;
  afterPing?: () => void;
}) {
  const { profile, activation, device, selected } = p;
  const history = useSessionDropHistory(
    profile,
    activation,
    device.id,
    selected.login,
  );
  const loaded = history?.rows;
  const summary = loaded ? summarizeDrops(loaded) : undefined;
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
  const rows: InfoRows = [
    [
      'Latência / perda (ping pelo concentrador)',
      pingQualityValue(sample, !isOffline && ping?.key === sessionKey),
    ],
    [
      'Quedas 24 h · 7 dias',
      summary ? `${summary.drops24h} · ${summary.drops7d}` : 'Carregando…',
    ],
    ['Última queda', latestDropCell(loaded, summary?.latest)],
    [
      'Disponibilidade 7 dias',
      <FieldValue key="avail" reason={NOT_COLLECTED} />,
    ],
  ];
  return (
    <DataBlock
      title="Qualidade"
      source="coleta local"
      age={readingAge(history?.at)}
      data={{
        state: 'ready',
        content: (
          <>
            <KeyValues rows={rows} />
            <div className="actions">
              <Button className="link-control" onClick={p.onHistory}>
                Ver histórico
              </Button>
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
