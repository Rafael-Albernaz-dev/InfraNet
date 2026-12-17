import { useState } from 'react';
import { DataBlock, type DataState } from '../../shared/ui/DataBlock';
import { DataTable } from '../../shared/ui/DataTable';
import { Select } from '../../shared/ui/Select';
import { Button } from '../../shared/ui/Button';
import { useScreenRead } from '../../shared/hooks/use-screen-read';
import { useOwnerDocument } from '../../shared/hooks/use-owner-document';
import { eventRoute } from '../../shared/event-navigation';
import { deviceRoute, useWorkspace } from '../../shared/workspace-context';
import { pppoeAPI } from '../../platform/wails/presentation';
import { eventDestination } from '../monitoring/event-actions';
import { formatDate } from '../equipment/network-format';
import type { HistoryProps } from './session-history-state';
import { sources, type Occurrence } from './session-timeline';
import { readTimeline, type Days } from './session-timeline-read';
import { PPPReadingAge } from './ppp-reading-age';

const columns = [
  'Quando',
  'O que foi',
  'Detalhe',
  'Duração',
  'Fontes',
  'IP',
  'Caller ID',
  'Interface',
  'Concentrador',
  'Mensagem do roteador',
];
function details(item: Occurrence) {
  return (
    <div className="timeline-detail">
      {item.detail || '—'}
      {item.messages.length > 0 && (
        <details onDoubleClick={(e) => e.stopPropagation()}>
          <summary className="muted">
            Linhas do roteador ({item.messages.length})
          </summary>
          {item.messages.map((text, i) => (
            <div className="mono" key={i}>
              {text}
            </div>
          ))}
        </details>
      )}
    </div>
  );
}
function kindStyle(item: Occurrence) {
  if (item.kind === 'Sem leitura') return 'muted';
  if (
    item.kind === 'Senha recusada' ||
    (item.kind === 'Queda' && item.event?.severity === 'medium')
  )
    return 'st-off';
}
function optionalCells(item: Occurrence, device: string) {
  const row = item.connection?.row;
  return (
    <>
      <td>{row?.address || '—'}</td>
      <td>{row?.caller_id || '—'}</td>
      <td>{row?.context?.interface || '—'}</td>
      <td>{device}</td>
      <td className="mono table-text-long">
        {item.messages.join('\n') || '—'}
      </td>
    </>
  );
}
function tableRow(
  item: Occurrence,
  device: string,
  ws: ReturnType<typeof useWorkspace>,
) {
  const target = item.event && eventDestination(item.event);
  const open =
    target?.id && ws?.openRoute
      ? () => ws.openRoute?.(eventRoute(target))
      : undefined;

  return (
    <tr
      key={item.kind + '|' + item.at}
      data-kind={item.kind}
      data-sources={item.sources.join('|')}
      tabIndex={open ? 0 : undefined}
      onDoubleClick={open}
      onKeyDown={(e) => {
        if (e.key === 'Enter' && e.target === e.currentTarget) open?.();
      }}
    >
      <td data-number={Date.parse(item.at)}>{formatDate(item.at)}</td>
      <td className={kindStyle(item)}>{item.kind}</td>
      <td>{details(item)}</td>
      <td>{item.duration || '—'}</td>
      <td className="muted">{item.sources.join(' · ')}</td>
      {optionalCells(item, device)}
    </tr>
  );
}

function TimelineTable({
  p,
  rows,
  days,
  setDays,
}: {
  p: HistoryProps;
  rows: Occurrence[];
  days: Days;
  setDays: (value: Days) => void;
}) {
  const ws = useWorkspace();
  const [notice, setNotice] = useState('');
  const options = (values: readonly string[]) =>
    values.map((value) => ({ value, label: value }));
  const exportCSV = async () => {
    const code = await pppoeAPI
      .exportHistory(p.profile, p.activation, p.device.id, p.login, '', days)
      .catch(() => 'ERROR');
    if (code === 'EXPORT_CANCELLED') setNotice('');
    else
      setNotice(code === 'OK' ? 'Arquivo CSV salvo.' : 'Falhou a exportação.');
  };
  return (
    <>
      <p className="muted">
        Conexões, linhas do log PPP e eventos deste login numa linha por
        acontecimento. Duplo clique numa linha com Evento abre a ficha do
        evento.
      </p>
      <DataTable
        tableId="session-timeline"
        aria-label="Histórico deste login"
        defaultColumns={columns.slice(0, 5).map((_, i) => 'column-' + i)}
        filters={[
          {
            id: 'kind',
            label: 'O que foi',
            options: options([...new Set(rows.map((item) => item.kind))]),
            matches: (row, value) => row.props['data-kind'] === value,
          },
          {
            id: 'sources',
            label: 'Fonte',
            options: options(sources),
            matches: (row, value) =>
              String(row.props['data-sources']).split('|').includes(value),
          },
        ]}
        extra={
          <Select
            aria-label="Período"
            value={days}
            onChange={(e) => setDays(Number(e.target.value) as Days)}
          >
            {[7, 30, 90].map((d) => (
              <option value={d} key={d}>
                Últimos {d} dias
              </option>
            ))}
          </Select>
        }
        toolbarEnd={
          <Button
            title="Exportar conexões do período com dados identificáveis de assinantes"
            onClick={() => void exportCSV()}
          >
            Exportar CSV
          </Button>
        }
        emptyMessage={() => 'Nada deste login no período'}
      >
        <thead>
          <tr>
            {columns.map((label) => (
              <th key={label}>{label}</th>
            ))}
          </tr>
        </thead>
        <tbody>{rows.map((item) => tableRow(item, p.device.name, ws))}</tbody>
      </DataTable>
      {notice && <p role="status">{notice}</p>}
    </>
  );
}
type Result = Awaited<ReturnType<typeof readTimeline>>;
export function SessionTimeline(p: HistoryProps) {
  const ws = useWorkspace();
  const [days, setDays] = useState<Days>(7);
  const [doc, attach] = useOwnerDocument();
  const [saved, setSaved] = useState<{ key: string; result: Result }>();
  const key = JSON.stringify([
    p.profile,
    p.activation,
    p.device.id,
    p.login,
    days,
  ]);
  const result = saved?.key === key ? saved.result : undefined;
  const status = useScreenRead({
    doc,
    scope: key,
    enabled: Boolean(p.profile && p.login),
    cadence: 10000,
    read: async (current) => {
      const result = await readTimeline(p, days, current);
      if (current()) setSaved({ key, result });
    },
  });
  const content = result && (
    <TimelineTable {...{ p, days, setDays, rows: result.rows }} />
  );
  let data: DataState = { state: 'loading' };
  if (result)
    data = result.failures.length
      ? {
          state: 'failed',
          reason: 'Falhou a leitura de ' + result.failures.join(', ') + '.',
          technical: result.failures.join(', '),
          retry: status.retry,
          previous: result.rows.length ? content : undefined,
        }
      : { state: 'ready', content };
  return (
    <DataBlock
      rootRef={attach}
      actions={
        ws?.openRoute && (
          <Button
            className="link-control"
            onClick={() => ws.openRoute?.(deviceRoute(p.device.id, 'Log'))}
          >
            Abrir o log inteiro do {p.device.name}
          </Button>
        )
      }
      title="Histórico deste login"
      source="coleta local + log do concentrador"
      age={<PPPReadingAge at={result?.at} />}
      data={data}
    />
  );
}
