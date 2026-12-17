import { useState, type CSSProperties } from 'react';
import type { ChartProps } from './Chart';
function last(values: (number | null)[]) {
  for (let i = values.length - 1; i >= 0; i--) {
    if (values[i] != null) return values[i];
  }
  return null;
}

type Props = {
  props: ChartProps;
  toggle: (index: number) => boolean | undefined;
};
function LegendItem({ props, toggle, index }: { index: number } & Props) {
  const s = props.series[index];
  const [visible, setVisible] = useState(true);
  const style = { '--cor': 'var(' + s.token + ')' } as CSSProperties;
  const content = (
    <>
      <i />
      {s.label} <b>{props.format(last(s.values))}</b>
    </>
  );
  if (!props.toggleSeries)
    return (
      <span className="ch-stat" style={style}>
        {content}
      </span>
    );
  return (
    <button
      type="button"
      className="ch-stat"
      style={style}
      aria-pressed={visible}
      onClick={() => setVisible(toggle(index + 1) ?? visible)}
    >
      {content}
    </button>
  );
}
export function ChartLegend({ props, toggle }: Props) {
  const status = props.live !== undefined && (
    <span className={props.live ? 'ch-vivo on' : 'ch-vivo'}>
      <i />
      {props.live ? 'Ao vivo' : 'Parado'}
      {props.liveCadence && ' · ' + props.liveCadence}
    </span>
  );
  const controls = props.toolbar && (
    <span className="chart-toolbar">{props.toolbar}</span>
  );
  return (
    <>
      {props.toggleSeries && (
        <div className="bar">
          {status}
          {controls}
        </div>
      )}
      <div className="ch-top">
        {props.series.map((s, index) => (
          <LegendItem key={s.label} {...{ props, toggle, index }} />
        ))}
        {props.toggleSeries && props.threshold && (
          <span className="muted chart-plan">{props.threshold.label}</span>
        )}
        {!props.toggleSeries && (
          <>
            {status}
            {controls}
          </>
        )}
      </div>
    </>
  );
}
