import { act, fireEvent, render, screen, within } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import {
  CollectorContext,
  localCollector,
} from '../../access/collector/collector-context';
import type { PolicyCatalog } from '../../../platform/wails/pulse-policy';
import { PulsePolicySettings } from './pulse-policy-settings';

const wire = vi.hoisted(() => ({ list: vi.fn(), write: vi.fn() }));
vi.mock('../../../platform/wails/equipment', async (original) => ({
  ...(await original<typeof import('../../../platform/wails/equipment')>()),
  pulsePolicy: wire,
}));
const standard = { ping_seconds: 10, losses_to_offline: 3, read_seconds: 60 };
const defaultSource = { kind: 'default' as const };
const sources = {
  ping_seconds: defaultSource,
  losses_to_offline: defaultSource,
  read_seconds: defaultSource,
};

function catalog(ping = 10): PolicyCatalog {
  return {
    read_at: new Date().toISOString(),
    default: {
      effective: { ...standard, ping_seconds: ping },
      own: { ...standard, ping_seconds: ping, revision: ping === 10 ? 0 : 1 },
      sources,
    },
    devices: [],
    rules: [],
    targets: [
      {
        target: { group_id: 'g1' },
        name: 'Torre Centro',
        inherited: standard,
        devices: 4,
        revision: 0,
      },
    ],
  };
}

function show(technician = false) {
  return render(
    <CollectorContext.Provider
      value={{
        status: localCollector,
        account: 'fixture',
        technician,
        update: () => {},
      }}
    >
      <PulsePolicySettings profile="profile" activation="active" />
    </CollectorContext.Provider>,
  );
}

async function flush() {
  await act(async () => Promise.resolve());
}

beforeEach(() => {
  wire.list.mockReset().mockResolvedValue({ code: 'OK', catalog: catalog() });
  wire.write.mockReset().mockResolvedValue({ code: 'OK' });
});
afterEach(() => {
  vi.useRealTimers();
});

describe('Configurações de ping e leitura', () => {
  it('recebe atualizações sem perder o foco, o valor digitado ou a revisão do rascunho', async () => {
    vi.useFakeTimers();
    const mounted = show();
    await flush();
    const input = screen.getByRole<HTMLInputElement>('spinbutton', {
      name: 'Ping a cada (padrão da empresa)',
    });
    input.focus();
    fireEvent.change(input, { target: { value: '45' } });
    wire.list.mockResolvedValue({ code: 'OK', catalog: catalog(30) });
    await act(async () => {
      await vi.advanceTimersByTimeAsync(8100);
    });
    expect(wire.list).toHaveBeenCalledTimes(2);
    expect(input.value).toBe('45');
    expect(input.ownerDocument.activeElement).toBe(input);
    fireEvent.click(screen.getByRole('button', { name: 'Salvar padrão' }));
    await flush();
    expect(wire.write).toHaveBeenCalledWith(
      'profile',
      'active',
      expect.objectContaining({
        revision: 0,
        policy: { ...standard, ping_seconds: 45 },
      }),
      false,
    );
    mounted.unmount();
    const calls = wire.list.mock.calls.length;
    await act(async () => {
      await vi.advanceTimersByTimeAsync(20000);
    });
    expect(wire.list).toHaveBeenCalledTimes(calls);
  });

  it('informa herança e impede salvar uma regra abaixo do piso', async () => {
    show();
    fireEvent.click(await screen.findByRole('button', { name: 'Nova regra' }));
    const dialog = within(screen.getByRole('dialog'));
    fireEvent.change(dialog.getByRole('combobox', { name: 'Grupo' }), {
      target: { value: 'g1' },
    });
    expect(dialog.getByPlaceholderText('herda: 10')).toBeTruthy();
    const reading = dialog.getByRole('spinbutton', {
      name: 'Leitura por SSH a cada',
    });
    fireEvent.change(reading, { target: { value: '30' } });
    expect(dialog.getByRole('alert').textContent).toContain('mínimo 60 s');
    const save = dialog.getByRole<HTMLButtonElement>('button', {
      name: 'Salvar regra',
    });
    expect(save.disabled).toBe(true);
    fireEvent.change(reading, { target: { value: '120' } });
    fireEvent.click(save);
    await flush();
    expect(wire.write).toHaveBeenCalledWith(
      'profile',
      'active',
      expect.objectContaining({
        group_id: 'g1',
        policy: { ping_seconds: 0, losses_to_offline: 0, read_seconds: 120 },
      }),
      false,
    );
  });

  it('deixa o técnico consultar sem ações de edição', async () => {
    show(true);
    expect(
      await screen.findByText('Você vê os valores; só o Administrador altera.'),
    ).toBeTruthy();
    expect(
      screen
        .getAllByRole<HTMLInputElement>('spinbutton')
        .every((field) => field.disabled),
    ).toBe(true);
    expect(screen.queryByRole('button', { name: 'Salvar padrão' })).toBeNull();
    expect(screen.queryByRole('button', { name: 'Nova regra' })).toBeNull();
    expect(screen.queryByRole('columnheader', { name: 'Ações' })).toBeNull();
  });
});
