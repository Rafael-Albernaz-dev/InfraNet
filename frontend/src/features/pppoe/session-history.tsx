import {
  useSessionHistory,
  type HistoryProps,
  type HistoryState,
} from './session-history-state';
import type { PPSessionHistory } from '../../platform/wails/presentation';
import type { Device } from '../equipment/equipment-api';
import { formatDate, formatDuration } from '../equipment/network-format';
import { DataBlock, type DataState } from '../../shared/ui/DataBlock';
import { DataTable } from '../../shared/ui/DataTable';
import { Button } from '../../shared/ui/Button';
import { Select } from '../../shared/ui/Select';
const labels = [
  'Conectou',
  'Desconectou',
  'Duração',
  'Motivo',
  'IP',
  'IPv6 prefixo',
  'IPv6 PD',
  'MAC',
  'Serviço',
  'Interface',
  'Concentrador',
];
function historyDuration(row: PPSessionHistory) {
  if (!row.connected_at) return '—';
  if (row.disconnected_at) {
    const seconds =
      (Date.parse(row.disconnected_at) - Date.parse(row.connected_at)) / 1000;
    return formatDuration(Math.max(0, seconds));
  }
  return row.kind === 'session' && !row.still_out ? 'em curso' : '—';
}

function historyCells(row: PPSessionHistory, device: Device) {
  const c = row.row.context;
  const values = [
    row.connected_at ? formatDate(row.connected_at) : '—',
    row.disconnected_at ? formatDate(row.disconnected_at) : '—',
    historyDuration(row),
    row.reason || '—',
    row.row.address || '—',
    '—',
    c?.delegated_prefix || '—',
    row.row.caller_id || '—',
    c?.service || '—',
    c?.interface || '—',
    device.name,
  ];
  if (row.kind === 'gap') return values.map((v, i) => (i < 4 ? v : '—'));
  return values;
}

function HistoryFilters({ s }: { s: HistoryState }) {
  const causes = new Set(
    [
      'Não informado nesta leitura',
      'Lacuna de coleta',
      s.reason,
      ...(s.result?.rows.map((row) => row.reason) || []),
    ].filter(Boolean),
  );
  return (
    <>
      <Select
        aria-label="Motivo"
        value={s.reason}
        onChange={(e) => {
          s.change();
          s.setReason(e.target.value);
        }}
      >
        <option value="">Motivo: todos</option>
        {Array.from(causes, (cause) => (
          <option key={cause}>{cause}</option>
        ))}
      </Select>
      <Select
        aria-label="Período"
        value={s.days}
        onChange={(e) => {
          s.change();
          s.setDays(Number(e.target.value));
        }}
      >
        <option value={30}>Últimos 30 dias</option>
        <option value={7}>Últimos 7 dias</option>
        <option value={90}>Últimos 90 dias</option>
        <option value={0}>Tudo</option>
      </Select>
    </>
  );
}
function HistoryContent({ s, device }: { s: HistoryState; device: Device }) {
  return (
    <>
      <DataTable
        tableId="session-connections"
        className="session-connections-table"
        aria-label="Histórico de conexões"
        emptyMessage={() => 'Nenhuma conexão neste período.'}
        extra={<HistoryFilters s={s} />}
        toolbarEnd={
          <Button onClick={() => void s.exportCSV()}>Exportar CSV</Button>
        }
        defaultColumns={[
          'column-0',
          'column-1',
          'column-2',
          'column-3',
          'column-4',
          'column-7',
          'column-10',
        ]}
      >
        <thead>
          <tr>
            {labels.map((label) => (
              <th key={label}>{label}</th>
            ))}
          </tr>
        </thead>
        <tbody>
          {s.result?.rows.map((row) => (
            <tr key={row.id}>
              {historyCells(row, device).map((v, i) => (
                <td key={labels[i]}>{v}</td>
              ))}
            </tr>
          ))}
        </tbody>
      </DataTable>
      {(s.cursor || s.result?.next) && (
        <div className="actions">
          {s.cursor && <Button onClick={s.change}>Primeira página</Button>}
          {s.result?.next && (
            <Button
              onClick={() => {
                s.setCursor(s.result?.next || '');
              }}
            >
              Próxima página
            </Button>
          )}
        </div>
      )}
      {s.notice && <p role="status">{s.notice}</p>}
    </>
  );
}
function historyData(s: HistoryState, device: Device): DataState {
  if (!s.result) return { state: 'loading' };
  if (s.result.error)
    return {
      state: 'failed',
      reason: s.result.error,
      technical: 'Projeção local indisponível',
      retry: s.retry,
    };
  return { state: 'ready', content: <HistoryContent s={s} device={device} /> };
}
export function SessionHistory(p: HistoryProps) {
  const s = useSessionHistory(p);
  return (
    <DataBlock
      rootRef={s.attachRoot}
      title="Histórico de conexões"
      source="coleta local"
      note={
        'O CSV contém dados identificáveis de assinantes. Horários com margem do ciclo de coleta. ' +
        'O histórico começa quando a coleta foi ligada.'
      }
      data={historyData(s, p.device)}
    />
  );
}
