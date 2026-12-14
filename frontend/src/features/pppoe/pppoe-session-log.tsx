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
import { Select } from '../../shared/ui/Select';
import {
  LOG_PERIODS,
  logEventLabel,
  logWhenText,
} from '../equipment/device-log-format';
import type { Device } from '../equipment/equipment-api';
import { PPPReadingAge } from './ppp-reading-age';

type Props = {
  profile: string;
  activation: string;
  device: Device;
  login: string;
  onFullLog?: () => void;
};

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
  rows,
  preview,
  periodControl,
}: {
  rows: LogRow[];
  preview: boolean;
  periodControl: React.ReactNode;
}) {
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
        </tr>
      </thead>
      <tbody>
        {rows.map((row, index) => (
          <tr
            key={`${row.at}|${row.message}|${index}`}
            data-meaning={pppLogMeaning(row)}
            data-device={row.device}
          >
            <td data-number={Date.parse(row.last_at || row.at) || ''}>
              {logWhenText(row)}
            </td>
            <td>{pppLogMeaning(row)}</td>
            <td className="table-text-long mono" title={row.message}>
              {row.message}
            </td>
            {!preview && <td>{row.device || '—'}</td>}
          </tr>
        ))}
      </tbody>
    </DataTable>
  );
}

type Read = { rows: LogRow[]; at?: string; error?: string };

async function readSessionLog(
  p: Props,
  period: LogPeriod,
  current: () => boolean,
): Promise<Read | undefined> {
  const rows: LogRow[] = [];
  let at: string | undefined;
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
    at ??= result.data.at;
    rows.push(...result.data.rows);
    if (p.onFullLog || !result.data.more || !result.data.rows.length)
      return { rows, at };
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
      {LOG_PERIODS.map(({ value, label }) => (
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
      age={<PPPReadingAge at={result?.at} />}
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
          rows={result?.rows || []}
          preview={Boolean(p.onFullLog)}
          periodControl={periodControl}
        />,
      )}
    />
  );
}
