import { useState } from 'react';
import {
  monitoringSeriesAPI,
  type MonitoringInterfaceRow,
  type MonitoringInterfacesData,
} from '../../platform/wails/monitoring';
import { useScreenRead } from '../../shared/hooks/use-screen-read';
import { Button } from '../../shared/ui/Button';
import { DataBlock } from '../../shared/ui/DataBlock';
import { DataTable } from '../../shared/ui/DataTable';
import { MonitoringSeriesCard } from './monitoring-series-card';
import {
  formatMbps,
  formatPtNum,
  type ActiveChartRange,
} from './monitoring-series-format';

type Props = {
  profile: string;
  activation: string;
  deviceId: string;
  deviceRevision: number;
  onActiveRange?: (range: ActiveChartRange) => void;
  onOpenLog?: () => void;
};

function formatPair(rx?: number, tx?: number): string {
  if (rx == null && tx == null) return '—';
  return `${formatMbps(rx)} / ${formatMbps(tx)}`;
}

function InterfaceTableRow({
  row,
  selected,
  onSelect,
}: {
  row: MonitoringInterfaceRow;
  selected: boolean;
  onSelect: (name: string) => void;
}) {
  const highUsage = row.peak_usage_pct != null && row.peak_usage_pct >= 80;
  const hasErrors = row.errors_24h > 0;
  return (
    <tr data-row-id={row.name}>
      <td>{row.name}</td>
      <td>{formatPair(row.rx_now_mbps, row.tx_now_mbps)}</td>
      <td>{formatPair(row.rx_avg_24h_mbps, row.tx_avg_24h_mbps)}</td>
      <td>{formatMbps(row.peak_24h_mbps)}</td>
      <td>
        {row.peak_usage_pct != null ? (
          <span className={highUsage ? 'st-aviso' : undefined}>
            {formatPtNum(row.peak_usage_pct, 0)} %
          </span>
        ) : (
          '—'
        )}
      </td>
      <td>
        <span className={hasErrors ? 'st-off' : undefined}>
          {formatPtNum(row.errors_24h, 0)}
        </span>
      </td>
      <td>
        <Button onClick={() => onSelect(row.name)} disabled={selected}>
          {selected ? 'No gráfico' : 'Ver no gráfico'}
        </Button>
      </td>
    </tr>
  );
}

function InterfacesTableBlock({
  result,
  rows,
  activeIface,
  onSelect,
  onRetry,
}: {
  result?: { code: string; data?: MonitoringInterfacesData };
  rows: MonitoringInterfaceRow[];
  activeIface: string;
  onSelect: (name: string) => void;
  onRetry: () => void;
}) {
  if (!result) {
    return (
      <DataBlock
        title="Interfaces monitoradas"
        source="coleta local"
        age="a cada 10 s"
        data={{ state: 'loading' }}
      />
    );
  }
  if (result.code !== 'OK' || !result.data) {
    return (
      <DataBlock
        title="Interfaces monitoradas"
        source="coleta local"
        data={{
          state: 'failed',
          reason: 'Não foi possível ler as interfaces monitoradas.',
          technical: result.code,
          retry: onRetry,
        }}
      />
    );
  }
  return (
    <DataBlock
      title="Interfaces monitoradas"
      source="coleta local"
      age="a cada 10 s"
      data={{
        state: rows.length ? 'ready' : 'empty',
        message:
          'Nenhuma interface estática coletada ainda para este equipamento.',
        content: (
          <DataTable tableId="mon-interfaces-table">
            <thead>
              <tr>
                <th>Interface</th>
                <th>Agora (↓ / ↑)</th>
                <th>Média 24 h (↓ / ↑)</th>
                <th>Pico 24 h</th>
                <th>Uso do link no pico</th>
                <th>Erros 24 h</th>
                <th />
              </tr>
            </thead>
            <tbody>
              {rows.map((r) => (
                <InterfaceTableRow
                  key={r.name}
                  row={r}
                  selected={r.name === activeIface}
                  onSelect={onSelect}
                />
              ))}
            </tbody>
          </DataTable>
        ),
      }}
    />
  );
}

export function MonitoringInterfacesTab({
  profile,
  activation,
  deviceId,
  deviceRevision,
  onActiveRange,
  onOpenLog,
}: Props) {
  const [host, setHost] = useState<HTMLDivElement | null>(null);
  const [selected, setSelected] = useState('');
  const [defaultIface, setDefaultIface] = useState('');
  const [result, setResult] = useState<{
    code: string;
    data?: MonitoringInterfacesData;
  }>();
  const [retryTick, setRetryTick] = useState(0);

  useScreenRead({
    doc: host?.ownerDocument,
    enabled: Boolean(profile && deviceId),
    scope: `mifaces|${profile}|${activation}|${deviceId}|${retryTick}`,
    cadence: 10000,
    read: async (current) => {
      try {
        const res = await monitoringSeriesAPI.interfaces(
          profile,
          activation,
          deviceId,
        );
        if (current()) setResult(res);
      } catch {
        if (current()) setResult({ code: 'SERVICE_UNAVAILABLE' });
      }
    },
  });

  const rows = result?.data?.interfaces || [];
  const activeIface = selected || defaultIface;
  const chartTitle = activeIface
    ? `Tráfego de ${activeIface}`
    : 'Tráfego de interface';

  return (
    <div ref={setHost}>
      <MonitoringSeriesCard
        profile={profile}
        activation={activation}
        deviceId={deviceId}
        deviceRevision={deviceRevision}
        kind="interface"
        iface={selected}
        onData={(data) => setDefaultIface(data.interface || '')}
        title={chartTitle}
        onActiveRange={onActiveRange}
        onOpenLog={onOpenLog}
      />
      <div className="sp10" />
      <InterfacesTableBlock
        result={result}
        rows={rows}
        activeIface={activeIface}
        onSelect={setSelected}
        onRetry={() => setRetryTick((n) => n + 1)}
      />
    </div>
  );
}
