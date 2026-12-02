import { act, render, screen } from '@testing-library/react';
import { expect, it, vi } from 'vitest';
import { data, device } from '../../shared/testing/equipment-test-fixture';
import { equipmentAPI } from '../../platform/wails/presentation';
import { RetainedPanels } from '../../shared/ui/RetainedPanels';
import { Equipment } from '../test-equipment-shell';

vi.mock('../../platform/wails/presentation', async () =>
  (await import('../../shared/testing/presentation-mock')).presentationMock({}),
);

it('leaves a stalled inventory read after fifteen seconds and retries on cadence', async () => {
  vi.useFakeTimers();
  vi.mocked(equipmentAPI.list)
    .mockImplementationOnce(() => new Promise(() => {}))
    .mockResolvedValue(data([device]));
  try {
    render(<Equipment profile="test" activation="active" connected />);
    expect(
      screen.getByRole('status', { name: 'Carregando' }),
    ).toBeInTheDocument();
    await act(() => vi.advanceTimersByTimeAsync(3_000));
    expect(equipmentAPI.list).toHaveBeenCalledTimes(1);
    expect(screen.getByText(/Ainda carregando · 3 s/)).toBeInTheDocument();
    await act(() => vi.advanceTimersByTimeAsync(12_000));
    expect(
      screen.queryByText('Carregando equipamentos…'),
    ).not.toBeInTheDocument();
    expect(screen.getByText(/Não carregou em 15 s/)).toBeInTheDocument();
    await act(() => vi.advanceTimersByTimeAsync(5_000));
    expect(equipmentAPI.list).toHaveBeenCalledTimes(2);
    expect(screen.getAllByText('Router X')[0]).toBeInTheDocument();
  } finally {
    vi.useRealTimers();
  }
});

it('pauses inventory polling for five hidden minutes and shows the saved rows when returning', async () => {
  vi.useFakeTimers();
  vi.mocked(equipmentAPI.list).mockReset();
  vi.mocked(equipmentAPI.list).mockResolvedValue(data([device]));
  const workspace = (current: string) => (
    <RetainedPanels
      current={current}
      limit={2}
      render={(route) =>
        route === 'inventory' ? (
          <Equipment profile="test" activation="active" connected />
        ) : (
          <h1>Eventos</h1>
        )
      }
    />
  );
  try {
    const view = render(workspace('inventory'));
    await act(() => vi.advanceTimersByTimeAsync(1));
    const lastTable = screen.getByRole('table', {
      name: 'Lista de equipamentos',
    });
    expect(equipmentAPI.list).toHaveBeenCalledTimes(1);
    view.rerender(workspace('events'));
    await act(() => vi.advanceTimersByTimeAsync(300_000));
    expect(equipmentAPI.list).toHaveBeenCalledTimes(1);
    view.rerender(workspace('inventory'));
    expect(screen.getByRole('table', { name: 'Lista de equipamentos' })).toBe(
      lastTable,
    );
    expect(screen.queryByRole('status', { name: 'Carregando' })).toBeNull();
    await act(() => vi.advanceTimersByTimeAsync(1));
    expect(equipmentAPI.list).toHaveBeenCalledTimes(2);
  } finally {
    vi.useRealTimers();
  }
});
