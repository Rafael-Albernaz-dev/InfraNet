import { useState } from 'react';
import { DataBlock, type DataState } from '../../shared/ui/DataBlock';
import { Button } from '../../shared/ui/Button';
import { Chart } from '../../shared/ui/Chart';
import type {
  PPReadResult,
  PPRow,
  PPTraffic,
} from '../../platform/wails/pppoe-types';
import { formatRate, formatVolume } from '../equipment/network-format';
import { SeriesTableView } from '../monitoring/monitoring-series-card';
import {
  buildChartSeries,
  formatGapCount,
} from '../monitoring/monitoring-series-format';
import { trafficScale } from './session-traffic-scale';
import { appliedSpeed } from './pppoe-plan';
import type { ReadState } from './pppoe-read-state';
import type { PPPoESessionDetailProps } from './pppoe-session-props';

function costNote(cost: PPReadResult['cost']) {
  const cadence = 'Lido a cada 2 s enquanto a aba está aberta.';
  if (!cost) return cadence;
  const cpu =
    cost.cpu_start != null && cost.cpu_end != null
      ? ` · CPU do concentrador ${cost.cpu_start} % → ${cost.cpu_end} %`
      : '';
  return `Custo desta leitura: ${cost.ssh_commands} comandos SSH · ${formatVolume(cost.ssh_bytes)}${cpu}. ${cadence}`;
}

function describe(values: (number | null)[]) {
  const sorted = values
    .filter((n): n is number => n != null)
    .sort((a, b) => a - b);
  return {
    mean: sorted.length
      ? sorted.reduce((a, b) => a + b, 0) / sorted.length
      : undefined,
    peak: sorted.at(-1),
    p95: sorted[Math.ceil(sorted.length * 0.95) - 1],
  };
}
const rate = (value?: number | null) =>
  value == null ? '—' : formatRate(value);
const time = (at: number) =>
  new Date(at * 1000).toLocaleTimeString('pt-BR', { hour12: false });
function planRate(row: PPRow) {
  const c = row.context;
  const limit = row.blocked
    ? c?.download_limit
    : c?.profile_download_limit || c?.download_limit;
  const value = Number(limit);
  return Number.isFinite(value) && value > 0 ? value : 0;
}
type Sample = { traffic: PPTraffic; start: number };
function TrafficPlot({ sample, row }: { sample: Sample; row: PPRow }) {
  const [paused, pause] = useState<Sample>();
  const [table, setTable] = useState(false);
  const { traffic, start } = paused ?? sample;
  const pts = traffic.points.map((p) => ({
    at: (start + p.t) / 1000,
    avg: p.gap ? undefined : p.d,
    avg2: p.gap ? undefined : p.u,
    samples: p.gap ? 0 : 1,
  }));
  const series = buildChartSeries('traffic', pts);
  const [down, up] = series.map((s) => describe(s.values));
  const plan = planRate(row);
  const stats: [string, string][] = [];
  for (const [direction, values] of [
    ['Download', down],
    ['Upload', up],
  ] as const) {
    stats.push(
      [direction + ' média', rate(values.mean)],
      [direction + ' pico', rate(values.peak)],
      [direction + ' p95', rate(values.p95)],
    );
  }
  stats.push(['Sem leitura', formatGapCount(traffic.gaps)]);
  const controls = (
    <>
      <Button onClick={() => pause(paused ? undefined : sample)}>
        {paused ? 'Retomar' : 'Pausar'}
      </Button>
      <Button onClick={() => setTable(!table)}>
        {table ? 'Ver gráfico' : 'Ver tabela'}
      </Button>
    </>
  );
  if (table)
    return (
      <>
        {controls}
        <SeriesTableView
          kind="traffic"
          span="10m"
          pts={pts}
          format={rate}
          time={time}
        />
      </>
    );
  return (
    <>
      <Chart
        label={'Gráfico de tráfego de ' + row.login}
        x={pts.map((p) => p.at)}
        series={series}
        format={rate}
        formatX={time}
        xSteps={[30]}
        windowSeconds={300}
        toggleSeries
        live
        liveCadence="a cada 2 s"
        toolbar={controls}
        threshold={
          plan ? { value: plan, label: 'Plano ' + rate(plan) } : undefined
        }
        yRange={trafficScale(plan, down.peak, up.peak)}
      />
      <div className="mon-stats">
        {stats.map(([label, value]) => (
          <div key={label}>
            <span>{label}</span>
            <b>{value}</b>
          </div>
        ))}
      </div>
    </>
  );
}

function trafficData(row: PPRow, s: ReadState): DataState {
  if (row.state === 'OFFLINE')
    return { state: 'ready', content: <p>Sem leitura: sessão OFFLINE</p> };
  const traffic = s.result?.rows[0]?.traffic;
  const start = Date.parse(s.result?.started_at || '');
  const content = (
    <>
      {row.blocked && (
        <p role="status">
          <span className="st-aviso">Cliente bloqueado</span> · o IP está no
          pool de bloqueio. Enquanto bloqueado, o tráfego fica perto de zero e o
          limite é de {appliedSpeed(row.context)}.
        </p>
      )}
      {traffic?.points.length && Number.isFinite(start) ? (
        <TrafficPlot row={row} sample={{ traffic, start }} />
      ) : (
        <span role="status" className="spin">
          Carregando tráfego…
        </span>
      )}
    </>
  );
  if (s.error)
    return {
      state: 'failed',
      reason: s.error,
      technical: s.failureReason || s.error,
      previous: traffic ? content : undefined,
      retry: () => void s.start('traffic'),
    };
  return { state: 'ready', content };
}
export function SessionTrafficTab(
  p: PPPoESessionDetailProps & { live: ReadState },
) {
  return (
    <DataBlock
      className="session-traffic-card"
      title="Tráfego"
      note="Download e upload desta sessão. Pausar congela o gráfico e mantém a leitura."
      age={p.selected.state === 'OFFLINE' ? undefined : 'a cada 2 s'}
      source={`SSH (${p.device.name})`}
      sourceNote={
        p.selected.state === 'OFFLINE'
          ? undefined
          : costNote(p.live.result?.cost)
      }
      data={trafficData(p.selected, p.live)}
    />
  );
}
