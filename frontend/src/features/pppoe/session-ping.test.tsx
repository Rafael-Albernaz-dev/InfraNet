import { render, screen } from '@testing-library/react';
import { expect, it } from 'vitest';
import type { Device } from '../equipment/equipment-api';
import { SessionConnectivityTab } from './pppoe-session-info';

const props = {
  profile: 'p',
  activation: 'a',
  observation: 'o',
  row: 'r',
  address: '198.51.100.1',
  uptime: { known: true, min: 1, max: 2 },
  disabled: false,
  isOffline: false,
  device: {
    id: 'd',
    name: 'CCR sintético',
    active: true,
    revision: 1,
    fingerprint: 'SHA256:synthetic',
  } as Device,
};
it('shows OFFLINE without starting SSH or exposing a ping action', () => {
  render(<SessionConnectivityTab {...props} isOffline />);
  expect(screen.getByText('Sem leitura: sessão OFFLINE')).toBeVisible();
  expect(
    screen.queryByRole('button', { name: 'Ping' }),
  ).not.toBeInTheDocument();
});
