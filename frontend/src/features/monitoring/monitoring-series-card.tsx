import { deviceRoute, useWorkspace } from '../../shared/workspace-context';
import { useCallback, useEffect, useState } from 'react';
import {
  type MonitoringBucketPoint,
  type MonitoringSeriesData,
  type MonitoringSeriesKind,
  type MonitoringWindow,
} from '../../platform/wails/monitoring';
import { useSeriesRead } from './use-monitoring-series-read';
import { useScreenActive } from '../../shared/screen-visibility';
import { Button } from '../../shared/ui/Button';
import { Chart, type ChartEventMarker } from '../../shared/ui/Chart';
import { DataBlock } from '../../shared/ui/DataBlock';
import { DataTable } from '../../shared/ui/DataTable';
import { Tabs } from '../../shared/ui/Tabs';
import {
  chartXSteps,
  formatChartX,
  formatPtNum,
  formatSeriesValue,
  MONITORING_WINDOWS,
  seriesLabels,
  seriesThreshold,
  windowPointHint,
  type ActiveChartRange,
} from './monitoring-series-format';
import { useMonitoringLiveSample } from './use-monitoring-live-sample';

type Props = {
  profile: string;
  activation: string;
  deviceId: string;
  deviceRevision?: number;
  kind: MonitoringSeriesKind;
  title: string;
  iface?: string;
  defaultWindow?: MonitoringWindow;
  period?: MonitoringWindow;
  onActiveRange?: (range: ActiveChartRange) => void;
  onOpenLog?: () => void;
  onData?: (data: MonitoringSeriesData) => void;
};

function buildChartSeries(
  kind: MonitoringSeriesKind,
  pts: MonitoringBucketPoint[],
) {
  const [labelA, labelB] = seriesLabels(kind);
  const s1 = pts.map((p) => (p.avg == null ? null : p.avg));
  const out: {
    label: string;
    token: '--chart-down' | '--chart-up';
    values: (number | null)[];
  }[] = [{ label: labelA, token: '--chart-down', values: s1 }];
  if (!labelB) return out;
  const dual =
    kind === 'traffic' ||
    kind === 'interface' ||
    kind === 'ap_traffic' ||
    kind === 'ap_signal' ||
    kind === 'ap_capacity';
  const s2 = pts.map((p) => {
    if (dual) return p.avg2 == null ? null : p.avg2;
    if (kind === 'volt') return p.min == null ? null : p.min;
    return p.max == null ? null : p.max;
  });
  out.push({ label: labelB, token: '--chart-up', values: s2 });
  return out;
}

function formatGapCount(gaps: number): string {
  if (gaps === 0) return 'nenhuma';
  if (gaps === 1) return '1 lacuna';
  return `${gaps} lacunas`;
}

function SessionStats({ data }: { data: MonitoringSeriesData }) {
  const items = [
    ['Agora', formatSeriesValue('sessions')(data.stats.now)],
    ['Mínimo', formatSeriesValue('sessions')(data.stats.min)],
    ['Máximo', formatSeriesValue('sessions')(data.stats.max)],
    [
      'Quedas bruscas',
      data.points.some((p) => p.samples > 0)
        ? data.points.filter((p) => p.drop).length
        : '—',
    ],
    ['Sem leitura', formatGapCount(data.stats.gaps)],
  ];
  return (
    <div className="mon-stats">
      {items.map(([label, value]) => (
        <div key={label}>
          <span>{label}</span>
          <b>{value}</b>
        </div>
      ))}
    </div>
  );
}

function SeriesStatsBar({
  kind,
  data,
}: {
  kind: MonitoringSeriesKind;
  data: MonitoringSeriesData;
}) {
  if (kind === 'sessions') return <SessionStats data={data} />;
  const fmt = formatSeriesValue(kind);
  const st = data.stats;
  const gapLabel = formatGapCount(st.gaps);
  if (kind === 'ap_capacity') {
    const usage =
      st.p95 != null && st.now2 != null && st.now2 > 0
        ? `${formatPtNum((st.p95 / st.now2) * 100, 0)} %`
        : '—';
    return (
      <div className="mon-stats">
        <div>
          <span>Vazão agora</span>
          <b>{fmt(st.now)}</b>
        </div>
        <div>
          <span>Vazão p95</span>
          <b>{fmt(st.p95)}</b>
        </div>
        <div>
          <span>Capacidade estimada</span>
          <b>{fmt(st.now2)}</b>
        </div>
        <div>
          <span>Uso no pico</span>
          <b>{usage}</b>
        </div>
        <div>
          <span>Sem leitura</span>
          <b>{gapLabel}</b>
        </div>
      </div>
    );
  }
  const worstLabel =
    kind === 'volt' ? 'Menor valor do período' : 'Maior valor do período';
  const worstVal = kind === 'volt' ? st.min : st.max;
  return (
    <div className="mon-stats">
      <div>
        <span>Agora</span>
        <b>{fmt(st.now)}</b>
      </div>
      <div>
        <span>Média do período</span>
        <b>{fmt(st.avg)}</b>
      </div>
      <div>
        <span>p95</span>
        <b>{fmt(st.p95)}</b>
      </div>
      <div>
        <span>{worstLabel}</span>
        <b>{fmt(worstVal)}</b>
      </div>
      <div>
        <span>Sem leitura</span>
        <b>{gapLabel}</b>
      </div>
    </div>
  );
}

export function SeriesTableView({
  kind,
  span,
  pts,
}: {
  kind: MonitoringSeriesKind;
  span: MonitoringWindow;
  pts: MonitoringBucketPoint[];
}) {
  const fmt = formatSeriesValue(kind);
  const fmtX = formatChartX(span);
  const [labelA, labelB] = seriesLabels(kind);
  const recent = pts.slice(-60).reverse();
  return (
    <DataTable tableId={`mon-series-${kind}`}>
      <thead>
        <tr>
          <th>Horário</th>
          <th>{labelA}</th>
          {labelB && <th>{labelB}</th>}
        </tr>
      </thead>
      <tbody>
        {recent.map((p) => (
          <tr key={p.at}>
            <td>{fmtX(p.at)}</td>
            <td>{fmt(p.avg)}</td>
            {labelB && (
              <td>{fmt(p.avg2 ?? (kind === 'volt' ? p.min : p.max))}</td>
            )}
          </tr>
        ))}
      </tbody>
    </DataTable>
  );
}

type BodyRenderArgs = {
  kind: MonitoringSeriesKind;
  title: string;
  span: MonitoringWindow;
  data: MonitoringSeriesData;
  showTable: boolean;
  compact?: boolean;
  control?: React.ReactNode;
  onZoom: (r: [number, number] | null) => void;
  onMarkerClick?: (m: ChartEventMarker) => void;
};

function seriesBodyContent(args: BodyRenderArgs) {
  const {
    kind,
    title,
    span,
    data,
    showTable,
    onZoom,
    onMarkerClick,
    compact,
    control,
  } = args;
  if (!data.supported) {
    return (
      <p className="muted">
        — ·{' '}
        {data.unsupported_reason ||
          'Esta versão/família ainda não é lida continuamente'}
      </p>
    );
  }
  const pts = data.points || [];
  if (pts.length === 0) {
    return (
      <p className="muted">
        — · Sem leituras salvas neste período (ou esta versão não informa este
        campo).
      </p>
    );
  }
  if (showTable) {
    return (
      <>
        {compact && control}
        <SeriesTableView kind={kind} span={span} pts={pts} />
      </>
    );
  }
  const threshold = seriesThreshold(
    kind,
    data.link_speed_mbps,
    data.stats.now2,
  );
  const isRealtime = span === '10m';
  const markersNote = isRealtime
    ? ''
    : ' Marcas: ↻ reinício · ✎ mudança de configuração · ■ sem resposta (clique leva ao Log).';
  return (
    <>
      <Chart
        x={pts.map((p) => p.at)}
        series={buildChartSeries(kind, pts)}
        format={formatSeriesValue(kind)}
        formatX={formatChartX(span)}
        xSteps={chartXSteps(span)}
        eventMarkers={data.markers}
        onMarkerClick={onMarkerClick}
        threshold={threshold}
        yRange={kind === 'volt' ? [18, 27] : undefined}
        zoomable
        onZoomChange={onZoom}
        live={isRealtime ? true : undefined}
        label={title}
        toolbar={compact ? control : undefined}
      />
      <SeriesStatsBar kind={kind} data={data} />
      {!compact && (
        <p className="muted">
          Cada ponto é a média de {windowPointHint(span)}, com o mínimo e o
          máximo guardados.
          {markersNote}
        </p>
      )}
      {Boolean(data.pruned_at) && (
        <p className="muted">
          Limite de armazenamento atingido: pontos mais antigos foram removidos
          automaticamente.
        </p>
      )}
    </>
  );
}

function SeriesBlockBody({
  result,
  title,
  span,
  kind,
  showTable,
  onWindow,
  onToggleTable,
  onZoom,
  onOpenLog,
  onRetry,
}: {
  result?: { code: string; data?: MonitoringSeriesData };
  title: string;
  span: MonitoringWindow;
  kind: MonitoringSeriesKind;
  showTable: boolean;
  onWindow?: (next: string) => void;
  onToggleTable: () => void;
  onZoom: (r: [number, number] | null) => void;
  onOpenLog?: () => void;
  onRetry: () => void;
}) {
  const isRealtime = span === '10m';
  const sourceText = isRealtime
    ? 'coleta local'
    : 'coleta local · histórico local';
  const ageText = isRealtime ? 'a cada 2 s' : undefined;
  if (!result) {
    return (
      <DataBlock
        title={title}
        source={sourceText}
        age={ageText}
        data={{ state: 'loading' }}
      />
    );
  }
  if (result.code !== 'OK' || !result.data) {
    return (
      <DataBlock
        title={title}
        source={sourceText}
        data={{
          state: 'failed',
          reason: 'Não foi possível ler a série de monitoramento.',
          technical: result.code,
          retry: onRetry,
        }}
      />
    );
  }
  const tableControl = (
    <Button onClick={onToggleTable}>
      {showTable ? 'Ver gráfico' : 'Ver tabela'}
    </Button>
  );
  return (
    <DataBlock
      title={title}
      source={sourceText}
      age={ageText}
      data={{
        state: 'ready',
        content: (
          <>
            {onWindow && (
              <div className="bar">
                <Tabs
                  label={`Período de ${title}`}
                  sub
                  items={MONITORING_WINDOWS}
                  value={span}
                  onChange={onWindow}
                />
                <span className="grow" />
                <span className="muted">
                  Arraste para ampliar · duplo clique volta
                </span>
                {tableControl}
              </div>
            )}
            {seriesBodyContent({
              kind,
              title,
              span,
              data: result.data,
              showTable,
              compact: !onWindow,
              control: tableControl,
              onZoom,
              onMarkerClick: onOpenLog,
            })}
          </>
        ),
      }}
    />
  );
}

function mergeLiveSamples(
  base: { code: string; data?: MonitoringSeriesData } | undefined,
  livePoints: MonitoringBucketPoint[],
): { code: string; data?: MonitoringSeriesData } | undefined {
  if (!base?.data || livePoints.length === 0) return base;
  const basePts = base.data.points || [];
  const lastAt = basePts.length ? basePts[basePts.length - 1].at : 0;
  const extra = livePoints.filter((p) => p.at > lastAt);
  const latest = livePoints[livePoints.length - 1];
  const merged = extra.length ? [...basePts, ...extra] : basePts;
  return {
    ...base,
    data: {
      ...base.data,
      points: merged,
      stats: {
        ...base.data.stats,
        now: latest.avg ?? base.data.stats.now,
        now2: latest.avg2 ?? base.data.stats.now2,
      },
    },
  };
}

function openMonitoringLog(
  workspace: ReturnType<typeof useWorkspace>,
  device: string,
) {
  if (workspace?.openRoute)
    return () => workspace.openRoute?.(deviceRoute(device, 'Log', 'Histórico'));
}

export function MonitoringSeriesCard({
  profile,
  activation,
  deviceId,
  deviceRevision = 1,
  kind,
  title,
  iface,
  defaultWindow = '24h',
  period,
  onActiveRange,
  onOpenLog,
  onData,
}: Props) {
  const workspace = useWorkspace();
  const [host, setHost] = useState<HTMLDivElement | null>(null);
  const [localSpan, setSpan] = useState<MonitoringWindow>(defaultWindow);
  const span = period ?? localSpan;
  const [showTable, setShowTable] = useState(false);
  const [zoom, setZoom] = useState<[number, number] | null>(null);
  const [result, setResult] = useState<{
    code: string;
    data?: MonitoringSeriesData;
  }>();
  const [retryTick, setRetryTick] = useState(0);

  const resolvedIface = result?.data?.interface;
  const chartTitle =
    kind === 'ap_traffic' && resolvedIface
      ? `Tráfego da ${resolvedIface}`
      : title;

  useEffect(() => {
    onActiveRange?.({ title: chartTitle, window: span, zoom });
  }, [chartTitle, span, zoom, onActiveRange]);

  const handleWindow = useCallback((next: string) => {
    setZoom(null);
    setSpan(next as MonitoringWindow);
  }, []);

  useSeriesRead(
    { profile, activation, deviceId, kind, iface, onData },
    {
      doc: host?.ownerDocument,
      span,
      retryTick,
      setResult,
    },
  );

  const screenActive = useScreenActive();
  const livePoints = useMonitoringLiveSample({
    enabled: span === '10m' && screenActive,
    doc: host?.ownerDocument,
    profile,
    activation,
    deviceId,
    revision: deviceRevision,
    kind,
    iface: iface || resolvedIface,
  });
  const effectiveResult =
    span === '10m' ? mergeLiveSamples(result, livePoints) : result;

  return (
    <div ref={setHost}>
      <SeriesBlockBody
        result={effectiveResult}
        title={chartTitle}
        span={span}
        kind={kind}
        showTable={showTable}
        onWindow={period ? undefined : handleWindow}
        onToggleTable={() => setShowTable((v) => !v)}
        onZoom={setZoom}
        onOpenLog={onOpenLog || openMonitoringLog(workspace, deviceId)}
        onRetry={() => setRetryTick((n) => n + 1)}
      />
    </div>
  );
}
