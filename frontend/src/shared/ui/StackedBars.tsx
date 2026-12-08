import type { CSSProperties } from 'react';

export type StackedBarCategory = {
  key: string;
  label: string;
  token: string;
  total: number;
};

export type StackedBarItem = {
  at: number;
  label: string;
  counts: Record<string, number>;
  total: number;
};

type Props = {
  categories: StackedBarCategory[];
  bars: StackedBarItem[];
  labelStride: number;
  ariaLabel: string;
  liveText?: string;
};

export function StackedBars({
  categories,
  bars,
  labelStride,
  ariaLabel,
  liveText,
}: Props) {
  const maxBar = Math.max(1, ...bars.map((b) => b.total));
  return (
    <>
      <div className="mon-lb-top">
        {categories.map((cat) => (
          <span
            key={cat.key}
            className="mon-lb-leg"
            style={{ '--cor': `var(${cat.token})` } as CSSProperties}
          >
            <i />
            {cat.label} <b>{cat.total.toLocaleString('pt-BR')}</b>
          </span>
        ))}
        <span className="grow" />
        {liveText && (
          <span className="ch-vivo on">
            <i />
            {liveText}
          </span>
        )}
      </div>
      <div className="mon-lb" role="img" aria-label={ariaLabel}>
        {bars.map((bar, idx) => {
          const title = `${bar.label} · ${categories
            .map((c) => `${c.label}: ${bar.counts[c.key] || 0}`)
            .join(' · ')}`;
          return (
            <div key={bar.at} className="mon-lb-col" title={title}>
              {[...categories].reverse().map((c) => {
                const count = bar.counts[c.key] || 0;
                const h = Math.round((count / maxBar) * 150);
                return (
                  <i
                    key={c.key}
                    style={{ height: `${h}px`, background: `var(${c.token})` }}
                  />
                );
              })}
              <small>{idx % labelStride === 0 ? bar.label : ''}</small>
            </div>
          );
        })}
      </div>
    </>
  );
}
