import { fireEvent, render, screen, within } from '@testing-library/react';
import { expect, it } from 'vitest';
import type { PPReadResult } from '../../platform/wails/presentation';
import { ConcentratorRadius } from './pppoe-diag-radius';

const result: PPReadResult = {
  scope: 'conc-radius-config',
  started_at: '2026-11-25T12:00:00Z',
  ended_at: '2026-11-25T12:00:01Z',
  duration_ns: 1000000000,
  remote_version: '7.14.3',
  rows: [],
};

function server(id: string, fields: Record<string, string>) {
  return {
    kind: 'radius-server',
    row_id: id,
    uptime: { known: false, min: 0, max: 0 },
    concentrator: { fields },
  };
}

it('marks a disabled server and masks only configured RADIUS secrets', () => {
  const rows = [
    server('*A', {
      address: '192.0.2.1',
      number: '0',
      disabled: 'yes',
      'radius-auth-configured': 'yes',
    }),
    server('*B', {
      address: '192.0.2.2',
      number: '1',
      disabled: 'no',
      'radius-auth-configured': 'no',
    }),
  ];
  render(<ConcentratorRadius result={{ ...result, rows }} />);
  const table = screen.getByRole('table', { name: 'Servidores RADIUS' });
  const disabled = within(table).getByRole('row', { name: /192.0.2.1/ });
  const enabled = within(table).getByRole('row', { name: /192.0.2.2/ });
  expect(disabled).toHaveAttribute('data-inativa');
  expect(within(disabled).getByText('X')).toBeVisible();
  expect(within(disabled).getByText('••••••')).toBeVisible();
  expect(enabled).not.toHaveAttribute('data-inativa');
  expect(within(enabled).getByTitle('Sem segredo')).toHaveTextContent('—');
  expect(
    within(table)
      .getAllByRole('columnheader')
      .map((header) => header.textContent?.trim()),
  ).toEqual([
    '',
    '#',
    'Service',
    'Called ID',
    'Domain',
    'Address',
    'Protocol',
    'Secret',
    'Certificate',
  ]);
  fireEvent.click(screen.getByRole('button', { name: 'Colunas' }));
  expect(
    screen.getByRole('checkbox', { name: 'Comentário' }),
  ).not.toBeChecked();
  expect(
    screen.getByRole('checkbox', { name: 'Requisições' }),
  ).not.toBeChecked();
});
