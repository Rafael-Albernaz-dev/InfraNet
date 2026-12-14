import { useState } from 'react';
import {
  deviceLogAPI,
  type LogPeriod,
  type LogRow,
} from '../../platform/wails/device-log';
import { eventsAPI, type EventRow } from '../../platform/wails/events';
import { useScreenRead } from '../../shared/hooks/use-screen-read';
import { DataBlock, type DataState } from '../../shared/ui/DataBlock';
import { DataTable } from '../../shared/ui/DataTable';
import { DeviceLink, SessionLink } from '../../shared/ui/ResourceLink';
import { Select } from '../../shared/ui/Select';
import { logWhenText } from '../equipment/device-log-format';
import { formatDuration } from '../equipment/network-format';
import { PPPReadingAge } from '../pppoe/ppp-reading-age';
import type { RadioEquipmentState } from './radio-equipment-state';
import type { RadioClient } from '../equipment/radio-api';

const periodOptions = [
  ['24h', 'Últimas 24 h'],
  ['7d', 'Últimos 7 dias'],
  ['30d', 'Últimos 30 dias'],
] as const;
type Period = Extract<LogPeriod, '24h' | '7d' | '30d'>;
type Disconnection = {
  log: LogRow;
  mac: string;
  reason: string;
  signal: string;
  returned: number | undefined;
};

function DisconnectedClient({
  client,
  mac,
}: {
  client?: RadioClient;
  mac: string;
}) {
  if (client?.login && client.session)
    return (
      <SessionLink
        session={{
          login: client.login,
          ip: client.session.address || '',
          concentratorId: client.session.concentrator_id,
          observationId: client.session.observation_id,
          rowId: client.session.row_id,
        }}
      />
    );
  const label = client?.login || client?.name || mac.toUpperCase();
  if (client?.cpe_id)
    return <DeviceLink id={client.cpe_id} name={label} as="link" />;
  return <>{label}</>;
}

function departures(logs: LogRow[], events: EventRow[]): Disconnection[] {
  const byTime = new Map(
    events.map((event) => [
      `${event.subject.toLowerCase()}|${Date.parse(event.started_at)}`,
      event,
    ]),
  );
  const later = new Map<string, number>();
  const ordered = logs
    .slice()
    .sort((a, b) => Date.parse(b.at) - Date.parse(a.at));
  const disconnected: Disconnection[] = [];
  for (const log of ordered) {
    const match =
      /\b([0-9a-f]{2}(?::[0-9a-f]{2}){5})(?:@[^: ]+)?:\s*(disconnected|connected)\b(?:,\s*(.*))?/i.exec(
        log.message,
      );
    if (!match) continue;
    const mac = match[1].toLowerCase();
    const at = Date.parse(log.at);
    if (!Number.isFinite(at)) continue;
    if (match[2].toLowerCase() === 'connected') {
      later.set(mac, at);
      continue;
    }
    const proof = byTime.get(`${mac}|${at}`);
    const signal =
      proof?.after ||
      /signal strength\s+(-?\d+)/i.exec(match[3] || '')?.[1] ||
      '';
    const reason =
      proof?.before || (match[3] || '').replace(/,?\s*signal strength.*$/i, '');
    disconnected.push({
      log,
      mac,
      signal,
      reason: /^extensive data loss$/i.test(reason)
        ? 'Perda de dados (extensive data loss)'
        : reason,
      returned: later.get(mac),
    });
    later.delete(mac);
  }
  return disconnected;
}

function DisconnectionReturn({
  returned,
  at,
}: {
  returned?: number;
  at: string;
}) {
  return (
    <>
      <td>
        {returned ? formatDuration((returned - Date.parse(at)) / 1000) : '—'}
      </td>
      <td>
        {returned ? (
          <span className="st-on">Voltou</span>
        ) : (
          <span className="st-off" title="Sem reconexão registrada no período">
            Não voltou
          </span>
        )}
      </td>
    </>
  );
}
function DisconnectionTable({
  state,
  rows,
  period,
  choose,
}: {
  state: RadioEquipmentState;
  rows: Disconnection[];
  period: Period;
  choose: (value: Period) => void;
}) {
  const select = (
    <Select
      aria-label="Período das desconexões"
      value={period}
      onChange={(e) => choose(e.target.value as Period)}
    >
      {periodOptions.map(([value, label]) => (
        <option key={value} value={value}>
          {label}
        </option>
      ))}
    </Select>
  );
  const clients = new Map(
    state.reading?.clients.map((client) => [client.mac.toLowerCase(), client]),
  );
  return (
    <DataTable
      tableId="ap-disconnections"
      aria-label="Desconexões recentes"
      extra={select}
      filters={[
        {
          id: 'reason',
          label: 'Motivo',
          options: Array.from(
            new Set(rows.map((row) => row.reason).filter(Boolean)),
          ).map((reason) => ({ value: reason, label: reason })),
          matches: (row, reason) => row.props['data-reason'] === reason,
        },
        {
          id: 'returned',
          label: 'Voltou',
          options: [
            { value: 'yes', label: 'Voltou' },
            { value: 'no', label: 'Sem retorno no log' },
          ],
          matches: (row, returned) => row.props['data-returned'] === returned,
        },
      ]}
      emptyMessage={() => 'Nenhuma estação saiu deste AP no período'}
    >
      <thead>
        <tr>
          <th>Quando</th>
          <th>Cliente</th>
          <th>Motivo</th>
          <th>Sinal antes</th>
          <th>Ficou fora</th>
          <th>Voltou</th>
        </tr>
      </thead>
      <tbody>
        {rows.map(({ log, mac, reason, signal, returned }, i) => (
          <tr
            key={`${mac}|${log.at}|${i}`}
            data-reason={reason}
            data-returned={returned ? 'yes' : 'no'}
          >
            <td data-number={Date.parse(log.at)}>
              {logWhenText({ ...log, last_at: log.at })}
            </td>
            <td>
              <DisconnectedClient client={clients.get(mac)} mac={mac} />
            </td>
            <td title={reason}>{reason || '—'}</td>
            <td
              className={signal && Number(signal) <= -70 ? 'st-off' : undefined}
            >
              {signal ? `${signal.replace(/^-/, '−')} dBm` : '—'}
            </td>
            <DisconnectionReturn returned={returned} at={log.at} />
          </tr>
        ))}
      </tbody>
    </DataTable>
  );
}

type Snapshot = {
  key: string;
  rows: Disconnection[];
  at?: string;
  error?: string;
};

function disconnectionData(
  value: Snapshot | undefined,
  retry: () => void,
  content: React.ReactNode,
): DataState {
  if (!value) return { state: 'loading' };
  if (value.error)
    return {
      state: 'failed',
      reason: 'Não foi possível carregar as desconexões.',
      technical: value.error,
      retry,
    };
  return { state: 'ready', content };
}

export function APDisconnections({ state }: { state: RadioEquipmentState }) {
  const { profile, activation, device } = state;
  const [period, setPeriod] = useState<Period>('24h');
  const [root, setRoot] = useState<HTMLDivElement | null>(null);
  const [saved, setSaved] = useState<Snapshot>();
  const key = JSON.stringify([profile, activation, device.id, period]);
  const value = saved?.key === key ? saved : undefined;
  const status = useScreenRead({
    doc: root?.ownerDocument,
    enabled: Boolean(root && profile),
    scope: key,
    cadence: 10_000,
    read: async (current) => {
      const input = { device_id: device.id, period };
      try {
        const [log, events] = await Promise.all([
          deviceLogAPI.list(profile, activation, {
            ...input,
            category: 'wireless',
          }),
          eventsAPI.list(profile, activation, {
            ...input,
            kind: 'WIRELESS_DROP',
          }),
        ]);
        if (
          !current() ||
          log.profile_id !== profile ||
          log.activation_id !== activation
        )
          return;
        if (log.code !== 'OK' || !log.data) {
          setSaved((previous) =>
            previous?.key === key && !previous.error
              ? previous
              : { key, rows: [], error: log.code },
          );
          return;
        }
        const related =
          events.profile_id === profile && events.activation_id === activation
            ? events.data?.rows
            : undefined;
        setSaved({
          key,
          at: log.data.at,
          rows: departures(log.data.rows, related || []),
        });
      } catch {
        if (current())
          setSaved((previous) =>
            previous?.key === key && !previous.error
              ? previous
              : { key, rows: [], error: 'SERVICE_UNAVAILABLE' },
          );
      }
    },
  });
  return (
    <DataBlock
      rootRef={setRoot}
      title="Desconexões recentes"
      source={`log do ${device.name}`}
      note="Motivo e sinal vêm do log wireless. O tempo fora exige uma reconexão registrada."
      age={<PPPReadingAge at={value?.at} />}
      data={disconnectionData(
        value,
        status.retry,
        value && (
          <DisconnectionTable
            state={state}
            rows={value.rows}
            period={period}
            choose={setPeriod}
          />
        ),
      )}
    />
  );
}
