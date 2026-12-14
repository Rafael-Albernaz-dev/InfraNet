import { render } from '@testing-library/react';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { createPortal } from 'react-dom';
import { Chart } from './Chart';
import { groupChartEvents } from './chart-event-markers';
import type { ChartProps } from './Chart';
import { ScreenVisibility } from '../screen-visibility';

const calls = vi.hoisted(() => ({
  create: vi.fn(),
  setData: vi.fn(),
  destroy: vi.fn(),
  redraw: vi.fn(),
}));

type PlotOptions = {
  series: object[];
  axes: object[];
  width: number;
  height: number;
};

vi.mock('uplot', () => {
  function Plot(options: PlotOptions, data: unknown, host: HTMLElement) {
    calls.create(options, data, host.isConnected);
    return {
      ...options,
      setData: calls.setData,
      destroy: calls.destroy,
      redraw: calls.redraw,
      setSize: vi.fn(),
    };
  }
  return {
    default: Object.assign(Plot, {
      paths: { spline: () => () => null },
      rangeNum: () => [0, 1],
    }),
  };
});

const props: ChartProps = {
  x: [1, 2, 3],
  series: [{ label: 'Download', token: '--chart-down', values: [3, null, 5] }],
  format: String,
  formatX: String,
  xSteps: [1],
  label: 'Tráfego',
};

beforeEach(() => {
  vi.clearAllMocks();
  vi.spyOn(HTMLElement.prototype, 'clientWidth', 'get').mockReturnValue(640);
  vi.spyOn(HTMLElement.prototype, 'clientHeight', 'get').mockReturnValue(160);
});

afterEach(() => {
  vi.restoreAllMocks();
});

it('preserva null nas lacunas, atualiza a mesma instância e a destrói ao desmontar', () => {
  const view = render(<Chart {...props} />);
  expect(calls.create.mock.calls[0][1]).toEqual([
    [1, 2, 3],
    [3, null, 5],
  ]);
  view.rerender(
    <Chart
      {...props}
      x={[1, 2, 3, 4]}
      series={[{ ...props.series[0], values: [3, null, 5, 7] }]}
    />,
  );
  expect(calls.create).toHaveBeenCalledOnce();
  expect(calls.setData).toHaveBeenLastCalledWith([
    [1, 2, 3, 4],
    [3, null, 5, 7],
  ]);
  view.unmount();
  expect(calls.destroy).toHaveBeenCalledOnce();
});

it('mede a aba de fundo só depois de anexada e mantém a instância ao alternar abas', () => {
  const view = render(<div />);
  const root = view.baseElement;
  const portal = root.ownerDocument.createElement('div');
  const chart = (active: boolean) =>
    createPortal(
      <ScreenVisibility.Provider value={active}>
        <Chart {...props} />
      </ScreenVisibility.Provider>,
      portal,
    );
  view.rerender(chart(false));
  expect(calls.create).not.toHaveBeenCalled();
  root.append(portal);
  view.rerender(chart(true));
  expect(calls.create).toHaveBeenCalledWith(
    expect.objectContaining({ width: 640, height: 160 }),
    [
      [1, 2, 3],
      [3, null, 5],
    ],
    true,
  );
  portal.remove();
  view.rerender(chart(false));
  expect(calls.destroy).not.toHaveBeenCalled();
  root.append(portal);
  view.rerender(chart(true));
  expect(calls.create).toHaveBeenCalledOnce();
  expect(calls.redraw).toHaveBeenCalled();
  view.unmount();
  portal.remove();
});

it('agrupa ocorrências a menos de 14 px e ignora as 40 variações de saúde', () => {
  const markers = [
    ...Array.from({ length: 40 }, (_, i) => ({
      at: i,
      kind: 'HEALTH_SPIKE',
      label: 'Variação',
      detail: 'CPU',
    })),
    { at: 1, kind: 'REBOOT', label: 'Reinício', detail: 'Reiniciou' },
    { at: 14, kind: 'CONFIG_CHANGE', label: 'Configuração', detail: 'Mudou' },
    { at: 28, kind: 'OFFLINE', label: 'Sem resposta', detail: 'Ping' },
  ];
  const groups = groupChartEvents(markers, (at) => at + 10, 500);
  expect(
    groups.map(({ markers: events }) => events.map(({ label }) => label)),
  ).toEqual([['Reinício', 'Configuração'], ['Sem resposta']]);
});
