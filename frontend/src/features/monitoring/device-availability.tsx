import { useState } from 'react';
import {
  monitoringSeriesAPI,
  type MonitoringAvailabilityData,
} from '../../platform/wails/monitoring';
import {
  eventsAPI,
  type EventRow,
  type EventsResult,
} from '../../platform/wails/presentation';
import type { Device } from '../equipment/equipment-api';
import { formatDate, formatDuration } from '../equipment/network-format';
import { FieldValue } from '../../shared/format/field-value';
import { DataBlock, type DataState } from '../../shared/ui/DataBlock';
import { DataTable } from '../../shared/ui/DataTable';
import { KeyValues } from '../../shared/ui/KeyValues';
import { useScreenRead } from '../../shared/hooks/use-screen-read';
import { eventKindLabel } from './events-format';
import { MonitoringSeriesCard } from './monitoring-series-card';
import { formatPtNum, type ActiveChartRange } from './monitoring-series-format';

const OUTAGE_KINDS = new Set(['OFFLINE', 'REBOOT', 'POWER_REBOOT']);
const UNAVAILABLE_SERIES_REASON =
  'Série contínua de disponibilidade ainda não armazenada (usa apenas eventos OFFLINE e Reinício salvos)';

type StopRow = {
  id: string;
  startedAt: string;
  endedText: string;
  durationSec?: number;
  reason: string;
};

function stopDurationSeconds(row: EventRow): number | undefined {
  if (!row.started_at || !row.ended_at) return undefined;
  const start = Date.parse(row.started_at);
  const end = Date.parse(row.ended_at);
  if (!Number.isFinite(start) || !Number.isFinite(end) || end < start) {
    return undefined;
  }
  return Math.round((end - start) / 1000);
}

function stopReason(row: EventRow): string {
  if (row.kind === 'OFFLINE') {
    return row.reason || 'Sem resposta ao ping';
  }
  const detail = [row.before, row.after].filter(Boolean).join(' → ');
  const base = eventKindLabel(row.kind);
  return detail ? `${base} (${detail})` : base;
}

function stopEndedText(row: EventRow): string {
  if (row.ended_at) return formatDate(row.ended_at);
  return row.kind === 'OFFLINE' ? 'Em aberto' : '—';
}

function buildStopRows(rows: EventRow[]): StopRow[] {
  return rows
    .filter((row) => OUTAGE_KINDS.has(row.kind))
    .map((row, index) => ({
      id: `${row.kind}-${row.started_at}-${index}`,
      startedAt: row.started_at,
      endedText: stopEndedText(row),
      durationSec: stopDurationSeconds(row),
      reason: stopReason(row),
    }));
}

function longestStopSummary(stops: StopRow[]): {
  value?: string;
  reason?: string;
} {
  let max: StopRow | undefined;
  for (const s of stops) {
    if (s.durationSec === undefined) continue;
    if (!max || s.durationSec > (max.durationSec ?? -1)) max = s;
  }
  if (max && max.durationSec !== undefined) {
    return {
      value: `${formatDuration(max.durationSec)} · ${formatDate(max.startedAt)}`,
    };
  }
  if (stops.length > 0) {
    return {
      reason: 'Paradas registradas sem horário de retorno fechado',
    };
  }
  return { reason: 'Nenhuma parada registrada nos últimos 30 dias' };
}

function AvailabilityKPIBlock({
  stops,
  avail,
}: {
  stops: StopRow[];
  avail?: MonitoringAvailabilityData;
}) {
  const longest = longestStopSummary(stops);
  const up7 =
    avail?.uptime_7d_pct != null
      ? `${formatPtNum(avail.uptime_7d_pct, 2)} %`
      : undefined;
  const up30 =
    avail?.uptime_30d_pct != null
      ? `${formatPtNum(avail.uptime_30d_pct, 2)} %`
      : undefined;
  const loss24 =
    avail?.loss_24h_pct != null
      ? `${formatPtNum(avail.loss_24h_pct, 1)} %`
      : undefined;
  return (
    <DataBlock
      title="Disponibilidade"
      source="coleta local"
      age="a cada 10 s"
      data={{
        state: 'ready',
        content: (
          <KeyValues
            rows={[
              [
                'Últimos 7 dias',
                <FieldValue
                  key="7d"
                  value={up7}
                  reason={UNAVAILABLE_SERIES_REASON}
                />,
              ],
              [
                'Últimos 30 dias',
                <FieldValue
                  key="30d"
                  value={up30}
                  reason={UNAVAILABLE_SERIES_REASON}
                />,
              ],
              [
                'Maior parada em 30 dias',
                <FieldValue
                  key="max"
                  value={longest.value}
                  reason={longest.reason}
                />,
              ],
              [
                'Perda 24 h',
                <FieldValue
                  key="lat"
                  value={loss24}
                  reason="Sem amostras de ping nas últimas 24 h"
                />,
              ],
            ]}
          />
        ),
      }}
    />
  );
}

function AvailabilityCards({
  stops,
  avail,
}: {
  stops: StopRow[];
  avail?: MonitoringAvailabilityData;
}) {
  return (
    <div>
      <AvailabilityKPIBlock stops={stops} avail={avail} />
      <div className="sp10" />
      <DataBlock
        title="Paradas em 30 dias"
        source="coleta local"
        data={{
          state: stops.length ? 'ready' : 'empty',
          message: 'Nenhuma parada ou reinício registrado nos últimos 30 dias.',
          content: (
            <>
              <DataTable tableId="device-availability-stops">
                <thead>
                  <tr>
                    <th>Início</th>
                    <th>Fim</th>
                    <th>Duração</th>
                    <th>Motivo</th>
                  </tr>
                </thead>
                <tbody>
                  {stops.map((s) => (
                    <tr key={s.id} data-row-id={s.id}>
                      <td>{formatDate(s.startedAt)}</td>
                      <td>{s.endedText}</td>
                      <td>
                        {s.durationSec !== undefined ? (
                          formatDuration(s.durationSec)
                        ) : (
                          <FieldValue reason="Duração não calculada nos eventos salvos" />
                        )}
                      </td>
                      <td>{s.reason}</td>
                    </tr>
                  ))}
                </tbody>
              </DataTable>
              <p className="muted">
                Vem dos eventos OFFLINE e Reinício do equipamento (Log ›
                Histórico).
              </p>
            </>
          ),
        }}
      />
    </div>
  );
}

/**
 * Displays 30-day availability KPIs and stop history derived from stored device events.
 */
export function DeviceAvailability({
  profile,
  activation,
  device,
  onActiveRange,
  onOpenLog,
}: {
  profile: string;
  activation: string;
  device: Device;
  onActiveRange?: (range: ActiveChartRange) => void;
  onOpenLog?: () => void;
}) {
  const [host, setHost] = useState<HTMLDivElement | null>(null);
  const [result, setResult] = useState<EventsResult>();
  const [avail, setAvail] = useState<MonitoringAvailabilityData>();
  const [refreshTick, setRefreshTick] = useState(0);
  useScreenRead({
    doc: host?.ownerDocument,
    enabled: Boolean(profile && device.id),
    scope: `avail|${profile}|${activation}|${device.id}|${refreshTick}`,
    cadence: 10000,
    read: async (current) => {
      try {
        const [res, av] = await Promise.all([
          eventsAPI.list(profile, activation, {
            period: '30d',
            device_id: device.id,
            limit: 500,
          }),
          monitoringSeriesAPI
            .availability(profile, activation, device.id)
            .catch(() => undefined),
        ]);
        if (!current()) return;
        setResult(res);
        if (av?.code === 'OK' && av.data) setAvail(av.data);
      } catch {
        if (current())
          setResult({
            code: 'SERVICE_UNAVAILABLE',
            profile_id: profile,
            activation_id: activation,
          });
      }
    },
  });
  let body: React.ReactNode;
  if (!result) {
    body = (
      <DataBlock
        title="Disponibilidade"
        source="coleta local"
        data={{ state: 'loading' }}
      />
    );
  } else if (result.code !== 'OK') {
    const failed: DataState = {
      state: 'failed',
      reason: 'Não foi possível ler os eventos salvos de disponibilidade.',
      technical: result.code,
      retry: () => setRefreshTick((n) => n + 1),
    };
    body = (
      <DataBlock title="Disponibilidade" source="coleta local" data={failed} />
    );
  } else {
    body = (
      <AvailabilityCards
        stops={buildStopRows(result.data?.rows || [])}
        avail={avail}
      />
    );
  }
  return (
    <div ref={setHost}>
      <MonitoringSeriesCard
        profile={profile}
        activation={activation}
        deviceId={device.id}
        deviceRevision={device.revision}
        kind="latency"
        title="Latência do ping (coletor → equipamento)"
        onActiveRange={onActiveRange}
        onOpenLog={onOpenLog}
      />
      <div className="sp10" />
      {body}
    </div>
  );
}
