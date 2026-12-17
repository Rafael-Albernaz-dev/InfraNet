import { act, render, screen } from '@testing-library/react';
import { expect, it, vi } from 'vitest';
import { equipmentAPI, pppoeAPI } from '../../platform/wails/presentation';
import { RadioCPEClient } from './radio-cpe-client';
import type { RadioEquipmentState } from './radio-equipment-state';

it('refreshes the PPP registration on the CPE even with the same observation', async () => {
  vi.useFakeTimers();
  const reply = { code: 'OK', profile_id: 'p', activation_id: 'a' };
  const row = {
    login: 'demo',
    row_id: 'r',
    address: '192.0.2.1',
    state: 'ONLINE',
  };
  const state = {
    profile: 'p',
    activation: 'a',
    device: { id: 'radio-demo', address: row.address },
    radio: { view: { link: { login: row.login, concentrator_id: 'd' } } },
  } as RadioEquipmentState;
  vi.spyOn(pppoeAPI, 'current').mockResolvedValue({
    ...reply,
    data: {
      current: {
        observation_id: 'obs',
        provenance: { ended_at: '2026-01-01T00:00:00Z' },
      },
    },
  } as never);
  vi.spyOn(equipmentAPI, 'get').mockResolvedValue({
    ...reply,
    data: { device: { name: 'Concentrador' } },
  } as never);
  const list = vi
    .spyOn(pppoeAPI, 'list')
    .mockResolvedValueOnce({
      ...reply,
      data: { rows: [{ ...row, catalog_missing: true }] },
    } as never)
    .mockResolvedValueOnce({
      ...reply,
      data: { rows: [{ ...row, catalog_ambiguous: true }] },
    } as never)
    .mockResolvedValue({
      ...reply,
      data: { rows: [{ ...row, catalog_profile: 'Plano A' }] },
    } as never);
  try {
    const view = render(<RadioCPEClient state={state} summary />);
    await act(() => vi.advanceTimersByTimeAsync(0));
    const missing = screen.getAllByText(
      'Sem cadastro local no roteador (autentica pelo RADIUS)',
    );
    expect(missing).toHaveLength(2);
    missing.forEach((field) => expect(field).toBeVisible());
    await act(() => vi.advanceTimersByTimeAsync(5000));
    expect(
      screen.getByText('Mais de um cadastro no roteador para este login'),
    ).toBeVisible();
    expect(
      screen.getByText('Nome não identificado nos cadastros do roteador'),
    ).toBeVisible();
    expect(screen.queryByText('Não informado nesta leitura')).toBeNull();
    await act(() => vi.advanceTimersByTimeAsync(5000));
    expect(screen.getByText('Cadastro sem nome de cliente')).toBeVisible();
    expect(screen.getByText('Plano A · cadastro PPP')).toBeVisible();
    view.unmount();
    await act(() => vi.advanceTimersByTimeAsync(10000));
    expect(list).toHaveBeenCalledTimes(3);
  } finally {
    vi.restoreAllMocks();
    vi.useRealTimers();
  }
});
