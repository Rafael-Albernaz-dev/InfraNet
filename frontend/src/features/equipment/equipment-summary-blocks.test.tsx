import { render, screen } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import { Summary } from './equipment-summary-blocks';
import { EquipmentSummaryRestarts } from './equipment-summary-restarts';
import type { Device } from './equipment-api';
import { RadioTransports } from './radio-contract';

vi.mock('./equipment-snapshot', () => ({
  useEquipmentSnapshot: () => ({ rows: [] }),
}));

function baseConcentrator(): Device {
  return {
    id: 'conc-1',
    name: 'RB4011-Concentrador-01',
    address: '192.0.2.7',
    port: 22,
    transport: RadioTransports.ssh,
    credential_id: 'cred-1',
    revision: 1,
    active: true,
    block: '',
    fingerprint: '',
    trust_origin: '',
    role: 'concentrator',
    pulse: {
      state: 'ONLINE',
      since: '',
      last_reply: '',
      checked_at: new Date().toISOString(),
    },
    result: {
      source: RadioTransports.ssh,
      family: 'v7',
      interfaces: [],
      quality: 'complete',
      identity: 'RB4011-Concentrador-01',
      board: 'RB4011',
      version: '7.14.3',
      uptime: '225d02:55:00',
      cpu_percent: 8,
      free_memory_bytes: 899 * 1024 * 1024,
      total_memory_bytes: 1024 * 1024 * 1024,
      observed_at: new Date(2026, 10, 17, 11, 7, 0).toISOString(),
    },
    monitoring: {
      temperature: 40,
      voltage: 26.2,
      uptime: { known: true, min: 19450500e9, max: 19450501e9 },
      clock_offset: { known: false, min: 0, max: 0 },
    },
    monitoring_at: new Date(2026, 10, 17, 11, 7, 0).toISOString(),
  };
}

describe('ficha do concentrador no Resumo', () => {
  it('mostra Estado ONLINE, Tensão em V e Último reinício calculado quando não há reinício visto', () => {
    const device = baseConcentrator();
    render(
      <>
        <Summary device={device} />
        <EquipmentSummaryRestarts profile="p" activation="a" device={device} />
      </>,
    );
    expect(screen.getByText('Estado').nextElementSibling).toHaveTextContent(
      'ONLINE',
    );
    expect(screen.getByText('Tensão').nextElementSibling).toHaveTextContent(
      '26,2 V',
    );
    const calculated = screen.getByText('Último reinício').nextElementSibling;
    expect(calculated).toHaveTextContent('06/04/2026 08:12');
    expect(calculated).toHaveTextContent('(calculado pelo tempo ligado)');
    expect(calculated).not.toHaveTextContent('—');
    expect(screen.getByText('Último').nextElementSibling).toHaveTextContent(
      '06/04/2026 08:12 (calculado pelo tempo ligado)',
    );
  });

  it('prioriza reinício visto pelo coletor e mantém Tensão ausente como Não informado nesta leitura', () => {
    const device = baseConcentrator();
    device.last_reboot = new Date(2026, 10, 10, 5, 30, 0).toISOString();
    device.monitoring!.voltage = undefined;
    render(<Summary device={device} />);
    expect(screen.getByText('Tensão').nextElementSibling).toHaveTextContent(
      'Não informado nesta leitura',
    );
    expect(
      screen.getByText('Último reinício').nextElementSibling,
    ).toHaveTextContent('10/11 05:30');
    expect(
      screen.getByText('Último reinício').nextElementSibling,
    ).not.toHaveTextContent('calculado');
  });
});
