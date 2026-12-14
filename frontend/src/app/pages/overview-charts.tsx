import { useState } from 'react';
import { Button } from '../../shared/ui/Button';
import { Chart } from '../../shared/ui/Chart';
import { DataBlock } from '../../shared/ui/DataBlock';
import { Tabs } from '../../shared/ui/Tabs';
import { useScreenRead } from '../../shared/hooks/use-screen-read';
import {
  monitoringSeriesAPI,
  type MonitoringSeriesData,
  type MonitoringWindow,
} from '../../platform/wails/monitoring';
import type { Device } from '../../features/equipment/equipment-api';
import {
  chartXSteps,
  formatChartX,
  formatPtNum,
  formatMbps,
  formatSeriesValue,
} from '../../features/monitoring/monitoring-series-format';
import { SeriesTableView } from '../../features/monitoring/monitoring-series-card';
import type { OverviewScope } from './overview-data';

const windows = [
  ['10m', 'Ao vivo'],
  ['24h', '24 h'],
  ['7d', '7 dias'],
] as const;

function useOverviewSeries(
  scope: OverviewScope,
  ids: string[],
  kind: 'sessions' | 'traffic',
  period: MonitoringWindow,
  onRate?: (rate?: number) => void,
) {
  const [root, setRoot] = useState<HTMLDivElement | null>(null);
  const [stored, setStored] = useState<{
    key: string;
    charts: MonitoringSeriesData[];
  }>();
  const { profile, activation, connected } = scope;
  const key = JSON.stringify([profile, activation, ids, period]);
  const data = stored?.key === key ? stored.charts : [];
  useScreenRead({
    doc: root?.ownerDocument,
    enabled: Boolean(root && connected && ids.length),
    scope: key,
    cadence: period === '10m' ? 2000 : 10_000,
    read: async (current) => {
      const snapshots = await Promise.all(
        ids.map((id) =>
          monitoringSeriesAPI
            .series(profile, activation, {
              device_id: id,
              kind,
              window: period,
            })
            .catch(() => undefined),
        ),
      );
      if (!current()) return;
      const charts = snapshots.flatMap((value, i) =>
        value?.code === 'OK' &&
        value.profile_id === profile &&
        value.activation_id === activation &&
        value.data?.supported &&
        value.data.device_id === ids[i] &&
        value.data.kind === kind &&
        value.data.window === period
          ? [value.data]
          : [],
      );
      setStored({ key, charts: charts.length === ids.length ? charts : [] });
      const stats = charts[0]?.stats;
      if (kind === 'traffic')
        onRate?.(
          stats?.now == null && stats?.now2 == null
            ? undefined
            : Math.max(stats.now ?? 0, stats.now2 ?? 0),
        );
    },
  });
  return { setRoot, data, connected };
}

export function OverviewChart({
  scope,
  devices,
  kind,
  onRate,
}: {
  scope: OverviewScope;
  devices: Device[];
  kind: 'sessions' | 'traffic';
  onRate?: (rate?: number) => void;
}) {
  const [period, setWindow] = useState<MonitoringWindow>('24h');
  const [showTable, setShowTable] = useState(false);
  const { setRoot, data, connected } = useOverviewSeries(
    scope,
    devices.map((device) => device.id),
    kind,
    period,
    onRate,
  );
  const title =
    kind === 'sessions'
      ? 'Sessões PPPoE online · todos os concentradores'
      : 'Link principal';
  const suffix =
    kind === 'traffic' && devices[0]
      ? [devices[0].name, data[0]?.interface].filter(Boolean).join(' ')
      : '';
  const items =
    kind === 'traffic'
      ? ([windows[0], ['1h', '1 h'], windows[1], windows[2]] as const)
      : windows;
  return (
    <DataBlock
      rootRef={setRoot}
      title={suffix ? `${title} · ${suffix}` : title}
      source={
        period === '10m' ? 'coleta local' : 'coleta local · histórico local'
      }
      data={{
        state: 'ready',
        content: (
          <>
            <div className="bar chart-controls">
              <Tabs
                sub
                items={items}
                value={period}
                onChange={setWindow}
                label={`Período · ${title}`}
              />
              <span
                className="muted chart-controls-hint"
                title="Arraste para ampliar · duplo clique volta"
              >
                Arraste para ampliar · duplo clique volta
              </span>
              <Button onClick={() => setShowTable((visible) => !visible)}>
                {showTable ? 'Ver gráfico' : 'Ver tabela'}
              </Button>
            </div>
            <Plot
              charts={connected ? data : []}
              showTable={showTable}
              period={period}
              kind={kind}
              title={title}
            />
          </>
        ),
      }}
    />
  );
}

function Plot({
  charts,
  period,
  kind,
  title,
  showTable,
}: {
  charts: MonitoringSeriesData[];
  showTable: boolean;
  period: MonitoringWindow;
  kind: 'traffic' | 'sessions';
  title: string;
}) {
  const points = charts[0]?.points || [];
  if (!points.length) return <p className="muted">—</p>;
  const x = points.map((point) => point.at);
  const buckets = charts.map(
    ({ points }) => new Map(points.map((point) => [point.at, point.avg])),
  );
  const totals = x.map((at) => {
    const samples = buckets.map((bucket) => bucket.get(at));
    return samples.every((value) => value != null)
      ? samples.reduce((sum, value) => sum + value, 0)
      : null;
  });
  const series =
    kind === 'traffic'
      ? [
          {
            label: 'Download',
            token: '--chart-down' as const,
            values: points.map((p) => p.avg ?? null),
          },
          {
            label: 'Upload',
            token: '--chart-up' as const,
            values: points.map((p) => p.avg2 ?? null),
          },
        ]
      : [
          {
            label: 'Sessões online',
            token: '--chart-down' as const,
            values: totals,
          },
        ];
  if (showTable) {
    const rows =
      kind === 'traffic'
        ? points
        : points.map((point, i) => ({
            ...point,
            avg: totals[i] ?? undefined,
            min: undefined,
            max: undefined,
          }));
    return <SeriesTableView kind={kind} span={period} pts={rows} />;
  }
  const fmt = kind === 'traffic' ? formatMbps : formatSeriesValue(kind);
  return (
    <>
      <Chart
        x={x}
        series={series}
        label={title}
        format={fmt}
        formatX={formatChartX(period)}
        xSteps={chartXSteps(period)}
        live={period === '10m' || undefined}
        zoomable
      />
      <OverviewChartStats kind={kind} data={charts[0]} totals={totals} />
    </>
  );
}

function OverviewChartStats({
  kind,
  data,
  totals,
}: {
  kind: 'traffic' | 'sessions';
  data: MonitoringSeriesData;
  totals: (number | null)[];
}) {
  const values = totals.filter((value) => value != null);
  const s = data.stats;
  const latest = totals.at(-1);
  const missing = totals.filter(
    (value, i) => value == null && (i === 0 || totals[i - 1] != null),
  ).length;
  const gaps = kind === 'traffic' ? s.gaps : missing;
  const gapLabel = gaps === 1 ? '1 lacuna' : `${formatPtNum(gaps)} lacunas`;
  const fields =
    kind === 'traffic'
      ? [
          ['Download média', formatMbps(s.avg)],
          ['Download pico', formatMbps(s.max)],
          ['Download p95', formatMbps(s.p95)],
          ['Upload média', formatMbps(s.avg2)],
          ['Upload pico', formatMbps(s.max2)],
          ['Upload p95', formatMbps(s.p952)],
          ['Sem leitura', gapLabel],
        ]
      : [
          ['Agora', latest == null ? '—' : formatPtNum(latest)],
          ['Mínimo', values.length ? formatPtNum(Math.min(...values)) : '—'],
          ['Máximo', values.length ? formatPtNum(Math.max(...values)) : '—'],
          ['Sem leitura', gapLabel],
        ];
  return (
    <div className="mon-stats chart-stats-grid">
      {fields.map(([label, value]) => (
        <div key={label}>
          <span>{label}</span>
          <b>{value}</b>
        </div>
      ))}
    </div>
  );
}
