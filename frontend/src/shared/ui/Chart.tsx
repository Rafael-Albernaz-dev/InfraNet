import { useEffect, useRef } from 'react';
import { useLatestRef } from '../hooks/use-latest-ref';
import { useScreenActive } from '../screen-visibility';
import type { CSSProperties } from 'react';
import uPlot from 'uplot';
import 'uplot/dist/uPlot.min.css';

export type ChartEventMarker = {
  at: number;
  kind: string;
  label: string;
  detail: string;
};

export type ChartThreshold = {
  value: number;
  label: string;
  includeInScale?: boolean;
};

export type ChartProps = {
  x: number[];
  series: {
    label: string;
    token: '--chart-down' | '--chart-up';
    values: (number | null)[];
  }[];
  format: (value: number | null) => string;
  formatX: (x: number) => string;
  xSteps: number[];
  markers?: number[];
  eventMarkers?: ChartEventMarker[];
  onMarkerClick?: (marker: ChartEventMarker) => void;
  threshold?: ChartThreshold;
  yRange?: [number, number];
  zoomable?: boolean;
  onZoomChange?: (range: [number, number] | null) => void;
  live?: boolean;
  label: string;
};

type Current = { current: ChartProps };
type Palette = { token: (name: string) => string; axis: string; grid: string };

function palette(el: HTMLElement): Palette {
  const css = getComputedStyle(el);
  const token = (name: string) => css.getPropertyValue(name).trim();
  return { token, axis: token('--g66'), grid: token('--chart-grade') };
}

function gradient(color: string) {
  return (u: uPlot) => {
    if (!color) return 'transparent';
    const fill = u.ctx.createLinearGradient(
      0,
      u.bbox.top,
      0,
      u.bbox.top + u.bbox.height,
    );
    fill.addColorStop(0, color + '59');
    fill.addColorStop(1, color + '05');
    return fill;
  };
}

function drawGaps(u: uPlot, color: string) {
  const [x, y] = u.data;
  if (!y) return;
  const { ctx, bbox } = u;
  ctx.save();
  ctx.fillStyle = color;
  ctx.globalAlpha = 0.55;
  for (let i = 0; i < x.length; i++) {
    if (y[i] != null) continue;
    let end = i;
    while (end + 1 < x.length && y[end + 1] == null) end++;
    const a = u.valToPos(x[Math.max(i - 1, 0)], 'x', true);
    const b = u.valToPos(x[Math.min(end + 1, x.length - 1)], 'x', true);
    ctx.fillRect(a, bbox.top, b - a, bbox.height);
    i = end;
  }
  ctx.restore();
}

function drawMarkers(u: uPlot, p: ChartProps, colors: Palette) {
  for (const i of p.markers || []) {
    const y = u.data[1]?.[i];
    if (y == null || u.data[0][i] == null) continue;
    const { ctx } = u;
    ctx.save();
    ctx.fillStyle = colors.token('--chart-alerta');
    ctx.strokeStyle = colors.token('--gff');
    ctx.lineWidth = 2;
    ctx.beginPath();
    ctx.arc(
      u.valToPos(u.data[0][i], 'x', true),
      u.valToPos(y, 'y', true),
      4 * devicePixelRatio,
      0,
      7,
    );
    ctx.fill();
    ctx.stroke();
    ctx.restore();
  }
}

function markerIcon(kind: string): { icon: string; cls: string } {
  if (kind === 'REBOOT' || kind === 'POWER_REBOOT') {
    return { icon: '↻', cls: 'ev-rein' };
  }
  if (kind === 'CONFIG_CHANGE') return { icon: '✎', cls: 'ev-cfg' };
  return { icon: '■', cls: 'ev-off' };
}

function renderOverlays(u: uPlot, el: HTMLElement, p: ChartProps) {
  el.querySelectorAll('.mon-mk').forEach((n) => n.remove());
  const dpr = devicePixelRatio || 1;
  const left = u.bbox.left / dpr;
  const boxTop = u.bbox.top / dpr;
  const height = u.bbox.height / dpr;
  const x0 = u.scales.x.min ?? 0;
  const x1 = u.scales.x.max ?? 0;
  const usedX: number[] = [];
  for (const ev of p.eventMarkers || []) {
    if (ev.at < x0 || ev.at > x1) continue;
    const px = left + u.valToPos(ev.at, 'x');
    if (!Number.isFinite(px)) continue;
    const { icon, cls } = markerIcon(ev.kind);
    const lane = usedX.filter((x) => Math.abs(x - px) < 160).length;
    usedX.push(px);
    const btn = el.ownerDocument.createElement('button');
    btn.type = 'button';
    btn.className = `mon-mk ${cls}`;
    btn.title = `${p.formatX(ev.at)} · ${ev.detail} · clique para ver no Log`;
    btn.style.left = `${px}px`;
    btn.style.top = `${boxTop}px`;
    btn.style.height = `${height}px`;
    const tag = el.ownerDocument.createElement('span');
    tag.style.top = `${2 + lane * 20}px`;
    if (px > el.clientWidth - 130) tag.className = 'esq';
    tag.textContent = `${icon} ${ev.label}`;
    btn.append(tag);
    btn.onclick = () => p.onMarkerClick?.(ev);
    el.append(btn);
  }
  if (!p.threshold) return;
  const py = u.valToPos(p.threshold.value, 'y');
  if (!Number.isFinite(py) || py < 0 || py > height) return;
  const line = el.ownerDocument.createElement('div');
  line.className = 'mon-mk mon-lim';
  line.style.left = `${left}px`;
  line.style.width = `${u.bbox.width / dpr}px`;
  line.style.top = `${boxTop + py}px`;
  const text = el.ownerDocument.createElement('span');
  text.textContent = p.threshold.label;
  line.append(text);
  el.append(line);
}

function tooltip(u: uPlot, tip: HTMLElement, el: HTMLElement, p: ChartProps) {
  const i = u.cursor.idx;
  tip.replaceChildren();
  if (i == null || (u.cursor.left ?? -1) < 0) {
    tip.style.display = 'none';
    return;
  }
  const time = el.ownerDocument.createElement('small');
  time.textContent = p.formatX(u.data[0][i]);
  tip.append(time);
  p.series.forEach((s, j) => {
    const line = el.ownerDocument.createElement('div');
    const dot = el.ownerDocument.createElement('i');
    const value = el.ownerDocument.createElement('b');
    dot.style.background = `var(${s.token})`;
    const y = u.data[j + 1]?.[i];
    value.textContent = y == null ? 'Sem amostra' : p.format(y);
    line.append(dot, el.ownerDocument.createTextNode(s.label), value);
    tip.append(line);
  });
  if (p.markers?.includes(i)) {
    const drop = el.ownerDocument.createElement('small');
    drop.textContent = 'Queda brusca';
    tip.append(drop);
  }
  tip.style.display = 'block';
  const left = u.bbox.left / devicePixelRatio + (u.cursor.left ?? 0);
  const width = tip.offsetWidth;
  tip.style.left = `${left + 12 + width > el.clientWidth ? left - width - 12 : left + 12}px`;
  tip.style.top = '10px';
}

function axes(p: Current, colors: Palette): uPlot.Axis[] {
  return [
    {
      stroke: colors.axis,
      font: '11px system-ui, sans-serif',
      size: 26,
      space: 72,
      incrs: p.current.xSteps,
      grid: { show: false },
      ticks: { stroke: colors.grid, size: 4 },
      values: (_u, values) => values.map(p.current.formatX),
    },
    {
      stroke: colors.axis,
      font: '11px system-ui, sans-serif',
      size: 62,
      space: 36,
      grid: { stroke: colors.grid, width: 1 },
      ticks: { show: false },
      values: (_u, values) => values.map(p.current.format),
    },
  ];
}

function computeYRange(
  p: Current,
  minVal: number,
  maxVal: number,
): [number, number] {
  const fixed = p.current.yRange;
  if (fixed) return fixed;
  const lo = minVal < 0 ? minVal - 5 : 0;
  let hi = Math.max(maxVal, 1);
  const th = p.current.threshold;
  if (th && th.includeInScale !== false) {
    hi = Math.max(hi, th.value * 1.12);
  }
  const ranged = uPlot.rangeNum(lo, hi, 0.1, true);
  return [lo < 0 ? (ranged[0] ?? lo) : 0, ranged[1] ?? hi];
}

function handleScaleChange(u: uPlot, key: string, el: HTMLElement, p: Current) {
  if (key !== 'x') return;
  const xs = u.data[0];
  if (p.current.zoomable && xs.length >= 2) {
    const x0 = xs[0];
    const x1 = xs[xs.length - 1];
    const mn = u.scales.x.min ?? x0;
    const mx = u.scales.x.max ?? x1;
    const zoomed = mn > x0 + 1 || mx < x1 - 1;
    p.current.onZoomChange?.(zoomed ? [mn, mx] : null);
  }
  renderOverlays(u, el, p.current);
}

function options(el: HTMLElement, tip: HTMLElement, p: Current): uPlot.Options {
  const colors = palette(el);
  const dragX = Boolean(p.current.zoomable);
  return {
    width: el.clientWidth,
    height: el.clientHeight,
    legend: { show: false },
    padding: [8, 22, 0, 0],
    series: [
      {},
      ...p.current.series.map((s) => ({
        label: s.label,
        stroke: colors.token(s.token),
        width: 1.75,
        fill: gradient(colors.token(s.token)),
        points: { show: false },
        paths: uPlot.paths.spline!(),
        spanGaps: false,
      })),
    ],
    cursor: {
      y: false,
      drag: { x: dragX, y: false, setScale: dragX },
      points: { size: 8, width: 2, stroke: colors.token('--gff') },
    },
    scales: {
      x: { time: false },
      y: { range: (_u, mn, mx) => computeYRange(p, mn, mx) },
    },
    axes: axes(p, colors),
    hooks: {
      drawClear: [(u) => drawGaps(u, palette(el).grid)],
      draw: [
        (u) => {
          drawMarkers(u, p.current, palette(el));
          renderOverlays(u, el, p.current);
        },
      ],
      setScale: [(u, key) => handleScaleChange(u, key, el, p)],
      setCursor: [(u) => tooltip(u, tip, el, p.current)],
    },
  };
}

function redrawTheme(plot: uPlot, el: HTMLElement, props: ChartProps) {
  const colors = palette(el);
  props.series.forEach((s, i) => {
    plot.series[i + 1].stroke = () => colors.token(s.token);
    plot.series[i + 1].fill = gradient(colors.token(s.token));
  });
  plot.axes.forEach((axis, i) => {
    axis.stroke = () => colors.axis;
    axis.ticks!.stroke = () => colors.grid;
    if (i === 1) axis.grid!.stroke = () => colors.grid;
  });
  plot.redraw(true, true);
}

function last(values: (number | null)[]) {
  for (let i = values.length - 1; i >= 0; i--) {
    if (values[i] != null) return values[i];
  }
  return null;
}

function chartData(props: ChartProps): uPlot.AlignedData {
  return [props.x, ...props.series.map((s) => s.values)];
}

function chartInputsChanged(old: ChartProps, next: ChartProps) {
  return (
    old.x !== next.x ||
    old.series !== next.series ||
    old.eventMarkers !== next.eventMarkers ||
    old.threshold !== next.threshold
  );
}

function observeChartTheme(el: HTMLElement, theme: MutationObserver) {
  theme.disconnect();
  for (let node = el.parentElement; node; node = node.parentElement) {
    theme.observe(node, {
      attributes: true,
      attributeFilter: ['data-theme', 'class'],
    });
  }
}

function mountChart(
  el: HTMLElement,
  current: Current,
  active: { current: boolean },
) {
  const tip = el.ownerDocument.createElement('div');
  tip.className = 'ch-tip';
  let instance: uPlot | undefined;
  let drawn = current.current;
  const measurable = () =>
    active.current &&
    el.isConnected &&
    el.clientWidth > 0 &&
    el.clientHeight > 0;
  const update = () => {
    if (
      !instance ||
      !measurable() ||
      !chartInputsChanged(drawn, current.current)
    )
      return;
    drawn = current.current;
    instance.setData(chartData(drawn));
  };
  const resizePlot = () => {
    if (!instance || !measurable()) return;
    if (
      instance.width === el.clientWidth &&
      instance.height === el.clientHeight
    )
      return;
    instance.setSize({ width: el.clientWidth, height: el.clientHeight });
  };
  const theme = new MutationObserver(() => {
    if (instance && measurable()) redrawTheme(instance, el, current.current);
  });
  const show = () => {
    if (!measurable()) return;
    observeChartTheme(el, theme);
    if (!instance) {
      el.append(tip);
      drawn = current.current;
      instance = new uPlot(options(el, tip, current), chartData(drawn), el);
      return;
    }
    resizePlot();
    update();
    redrawTheme(instance, el, current.current);
  };
  const resize = new ResizeObserver(() => (instance ? resizePlot() : show()));
  resize.observe(el);
  const close = () => {
    resize.disconnect();
    theme.disconnect();
    instance?.destroy();
    tip.remove();
  };
  return { show, update, close };
}

export function Chart(props: ChartProps) {
  const host = useRef<HTMLDivElement>(null);
  const controller = useRef<ReturnType<typeof mountChart> | null>(null);
  const active = useScreenActive();
  const visible = useLatestRef(active);
  const current = useLatestRef(props);
  useEffect(() => {
    const chart = mountChart(host.current!, current, visible);
    controller.current = chart;
    return () => {
      chart.close();
      controller.current = null;
    };
  }, [current, visible]);
  useEffect(() => {
    if (active) controller.current?.show();
  }, [active]);
  useEffect(() => {
    controller.current?.update();
  }, [props.x, props.series, props.eventMarkers, props.threshold]);
  return (
    <>
      <div className="ch-top">
        {props.series.map((s) => (
          <span
            key={s.label}
            className="ch-stat"
            style={{ '--cor': `var(${s.token})` } as CSSProperties}
          >
            <i />
            {s.label} <b>{props.format(last(s.values))}</b>
          </span>
        ))}
        {props.live !== undefined && (
          <span className={`ch-vivo ${props.live ? 'on' : ''}`}>
            <i />
            {props.live ? 'Ao vivo' : 'Parado'}
          </span>
        )}
      </div>
      <div ref={host} className="ch-plot" role="img" aria-label={props.label} />
    </>
  );
}
