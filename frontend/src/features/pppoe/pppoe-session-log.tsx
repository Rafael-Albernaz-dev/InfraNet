import { useLogMenu } from '../equipment/log-context-menu';
import { useState } from 'react';
import {
  deviceLogAPI,
  type LogPeriod,
  type LogRow,
} from '../../platform/wails/presentation';
import { useScreenRead } from '../../shared/hooks/use-screen-read';
import { deviceRoute, useWorkspace } from '../../shared/workspace-context';
import { Button } from '../../shared/ui/Button';
import { DataBlock, type DataState } from '../../shared/ui/DataBlock';
import type { TableRow } from '../../shared/ui/table-model';
import { DataTable } from '../../shared/ui/DataTable';
import { DeviceLink } from '../../shared/ui/ResourceLink';
import { Select } from '../../shared/ui/Select';
import { logEventLabel, logWhenText } from '../equipment/device-log-format';
import type { Device } from '../equipment/equipment-api';
import { PPPReadingAge } from './ppp-reading-age';

type Props = {
  profile: string;
  activation: string;
  device: Device;
  login: string;
  onFullLog?: () => void;
};

const periods: readonly [LogPeriod, string][] = [
  ['7d', 'Últimos 7 dias'],
  ['24h', 'Últimas 24 h'],
  ['30d', 'Últimos 30 dias'],
  ['90d', 'Últimos 90 dias'],
  ['1h', 'Última hora'],
];

function LogConcentrator({ row }: { row: LogRow }) {
  if (!row.device_id || !row.device) return <>{row.device || '—'}</>;
  return <DeviceLink id={row.device_id} name={row.device} as="link" />;
}

function LastSavedLogAge({ row }: { row?: LogRow }) {
  return (
    <span title="Última linha salva para este login">
      <PPPReadingAge at={row?.last_at || row?.at} />
    </span>
  );
}

function pppLogMeaning(row: LogRow) {
  const message = row.message.toLowerCase();
  if (message.includes('authentication failed')) return 'Senha recusada';
  if (/\b(?:authenticated|connected)\b/.test(message)) return 'Entrou';
  if (/\b(?:terminating|disconnected)\b/.test(message)) {
    const [, cause] = row.message.split(' - ', 2);
    if (cause === 'peer is not responding')
      return 'Saiu: sem resposta do roteador';
    if (cause === 'user request') return 'Saiu: pedido do cliente';
    return cause ? `Saiu: ${cause}` : 'Saiu';
  }
  return logEventLabel(row.event) || '—';
}

function SessionLogTable({
  login,
  rows,
  preview,
  periodControl,
}: {
  login: string;
  rows: LogRow[];
  preview: boolean;
  periodControl: React.ReactNode;
}) {
  const menu = useLogMenu(login);
  if (preview && !rows.length)
    return <p>Nenhuma linha deste login no período</p>;
  const meanings = Array.from(new Set(rows.map(pppLogMeaning))).sort();
  const devices = Array.from(
    new Set(rows.flatMap((row) => (row.device ? [row.device] : []))),
  ).sort();
  return (
    <DataTable
      plain={preview}
      tableId={preview ? undefined : 'session-ppp-log'}
      className="session-ppp-log-table"
      aria-label="Log PPP deste login"
      extra={periodControl}
      filters={[
        {
          id: 'meaning',
          label: 'O que foi',
          options: meanings.map((value) => ({ value, label: value })),
          matches: (row, value) => row.props['data-meaning'] === value,
        },
        ...(!preview
          ? [
              {
                id: 'device',
                label: 'Concentrador',
                options: devices.map((value) => ({ value, label: value })),
                matches: (row: TableRow, device: string) =>
                  row.props['data-device'] === device,
              },
            ]
          : []),
      ]}
      emptyMessage={() => 'Nenhuma linha deste login no período'}
    >
      <thead>
        <tr>
          <th>Quando</th>
          <th>O que foi</th>
          <th>Mensagem</th>
          {!preview && <th>Concentrador</th>}
          {!preview && <th>Tópicos</th>}
        </tr>
      </thead>
      <tbody>
        {rows.map((row, index) => (
          <tr
            key={`${row.at}|${row.message}|${index}`}
            onContextMenu={menu(row)}
            tabIndex={0}
            data-meaning={pppLogMeaning(row)}
            data-device={row.device}
          >
            <td data-number={Date.parse(row.last_at || row.at) || ''}>
              {logWhenText(row)}
            </td>
            <td
              className={
                pppLogMeaning(row) === 'Senha recusada' ? 'st-off' : undefined
              }
            >
              {pppLogMeaning(row)}
            </td>
            <td className="table-text-long mono" title={row.message}>
              {row.message}
            </td>
            {!preview && (
              <td>
                <LogConcentrator row={row} />
              </td>
            )}
            {!preview && (
              <td
                className="muted"
                title={row.topics || 'Sem tópicos no log salvo'}
              >
                {row.topics || '—'}
              </td>
            )}
          </tr>
        ))}
      </tbody>
    </DataTable>
  );
}

type Read = { rows: LogRow[]; error?: string };

async function readSessionLog(
  p: Props,
  period: LogPeriod,
  current: () => boolean,
): Promise<Read | undefined> {
  const rows: LogRow[] = [];
  for (;;) {
    const result = await deviceLogAPI.list(p.profile, p.activation, {
      device_id: p.device.id,
      category: 'ppp',
      login: p.login,
      period,
      offset: rows.length,
      limit: p.onFullLog ? 4 : 100,
    });
    if (!current()) return undefined;
    if (result.code !== 'OK' || !result.data)
      return { rows: [], error: result.code };
    if (
      result.profile_id !== p.profile ||
      result.activation_id !== p.activation
    )
      return undefined;
    rows.push(...result.data.rows);
    if (p.onFullLog || !result.data.more || !result.data.rows.length)
      return { rows };
  }
}

function logData(
  result: Read | undefined,
  retry: () => void,
  content: React.ReactNode,
): DataState {
  if (!result) return { state: 'loading' };
  if (result.error)
    return {
      state: 'failed',
      reason: 'Não foi possível carregar o log PPP deste login.',
      technical: result.error,
      retry,
    };
  return { state: 'ready', content };
}

export function SessionPPPLogBlock(p: Props) {
  const workspace = useWorkspace();
  const [period, setPeriod] = useState<LogPeriod>('7d');
  const [root, setRoot] = useState<HTMLDivElement | null>(null);
  const [stored, setStored] = useState<{ key: string; result: Read }>();
  const key = JSON.stringify([
    p.profile,
    p.activation,
    p.device.id,
    p.login,
    period,
    Boolean(p.onFullLog),
  ]);
  const result = stored?.key === key ? stored.result : undefined;
  const status = useScreenRead({
    doc: root?.ownerDocument,
    enabled: Boolean(root && p.profile && p.login),
    scope: key,
    cadence: 10_000,
    read: async (current) => {
      const result = await readSessionLog(p, period, current).catch(() => ({
        rows: [],
        error: 'SERVICE_UNAVAILABLE',
      }));
      if (current() && result)
        setStored((last) =>
          result.error && last?.key === key && !last.result.error
            ? last
            : { key, result },
        );
    },
  });
  const periodControl = (
    <Select
      aria-label="Período do log PPP"
      value={period}
      onChange={(e) => setPeriod(e.target.value as LogPeriod)}
    >
      {periods.map(([value, label]) => (
        <option key={value} value={value}>
          {label}
        </option>
      ))}
    </Select>
  );
  return (
    <DataBlock
      rootRef={setRoot}
      title={p.onFullLog ? 'Últimas linhas do log PPP' : 'Log PPP deste login'}
      source={`log do ${p.device.name}`}
      age={<LastSavedLogAge row={result?.rows[0]} />}
      note="Mensagens do concentrador preservadas como chegaram. O que foi descreve a ocorrência."
      actions={
        p.onFullLog ? (
          <Button onClick={p.onFullLog}>Ver o log PPP completo</Button>
        ) : (
          workspace?.openRoute && (
            <Button
              className="link-control"
              onClick={() =>
                workspace.openRoute?.(deviceRoute(p.device.id, 'Log'))
              }
            >
              Abrir o log inteiro do {p.device.name}
            </Button>
          )
        )
      }
      data={logData(
        result,
        status.retry,
        <SessionLogTable
          login={p.login}
          rows={result?.rows || []}
          preview={Boolean(p.onFullLog)}
          periodControl={periodControl}
        />,
      )}
    />
  );
}
