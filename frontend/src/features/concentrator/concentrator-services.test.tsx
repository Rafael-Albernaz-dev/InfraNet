import { render, screen } from '@testing-library/react';
import { expect, it } from 'vitest';
import { ConcentratorServices } from './concentrator-services';
import type { PPReadResult } from '../../platform/wails/presentation';

it('explains absent v6 VRF and warns only about a service open to all', () => {
  const result = {
    scope: 'conc-services',
    started_at: '2026-11-25T12:00:00Z',
    duration_ns: 1,
    remote_version: '6.49.13',
    ended_at: new Date().toISOString(),
    rows: [
      {
        kind: 'ip-services',
        uptime: { known: false, min: 0, max: 0 },
        concentrator: {
          fields: { name: 'telnet', open: 'yes', disabled: 'no' },
        },
      },
      {
        kind: 'ip-services',
        uptime: { known: false, min: 0, max: 0 },
        concentrator: { fields: { name: 'www', disabled: 'yes' } },
      },
    ],
  };
  const table: PPReadResult = result;
  render(<ConcentratorServices result={table} />);
  expect(
    screen.getAllByLabelText(
      'Sem valor: Este RouterOS v6 não informa VRF em serviços',
    ),
  ).toHaveLength(2);
  expect(screen.getByText('Ligado e aberto a qualquer endereço')).toBeVisible();
  expect(screen.getByLabelText('Sem valor: Serviço desligado')).toBeVisible();
});
