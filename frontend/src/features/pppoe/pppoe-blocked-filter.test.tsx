import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { beforeEach, expect, it, vi } from 'vitest';
import {
  pppCatalogAPI,
  pppoeAPI,
  type PPResult,
} from '../../platform/wails/presentation';
import type { Device } from '../equipment/equipment-api';
import { PPPoE } from './pppoe';

vi.mock('../../platform/wails/presentation', async () =>
  (await import('../../shared/testing/presentation-mock')).presentationMock(),
);

const device = {
  id: 'ccr1',
  name: 'CCR-CENTRO',
  address: '10.0.0.1',
  port: 22,
  role: 'concentrator',
  active: true,
  revision: 1,
} as Device;

function blockedPageResult(total: number, login: string): PPResult {
  return {
    code: 'OK',
    profile_id: 'p',
    activation_id: 'a',
    data: {
      total,
      next_cursor: total > 1 ? 'cur-blocked-2' : '',
      rows: [
        {
          row_id: 'r-' + login,
          remote_id: '*1',
          session_id: 's-1',
          login,
          address: '10.200.0.1',
          caller_id: '02:00:00:00:00:01',
          state: 'ONLINE',
          blocked: true,
          uptime: { known: true, min: 10e9, max: 10e9 },
          duplicates: 1,
        },
      ],
    },
  };
}

beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(pppoeAPI.current).mockResolvedValue({
    code: 'OK',
    profile_id: 'p',
    activation_id: 'a',
    data: {
      total: 1000,
      current: {
        observation_id: 'obs-1',
        count: 1000,
        online: 980,
        offline: 20,
        provenance: { ended_at: '2026-11-24T10:00:00Z' },
        quality: { status: 'complete' },
      },
    },
  });
  vi.mocked(pppCatalogAPI.summary).mockResolvedValue({
    code: 'OK',
    profile_id: 'p',
    activation_id: 'a',
    data: {
      total: 0,
      summary: {
        online: 980,
        offline: 20,
        blocked: 40,
        drops_today: 0,
        plans: 1,
        servers: 1,
        invalid_servers: 0,
        falling_servers: 0,
        unlinked_servers: 0,
      },
    },
  });
  vi.mocked(pppoeAPI.list).mockResolvedValue(
    blockedPageResult(40, 'cliente-bloq-01'),
  );
});

it('sends state BLOCKED to pppoe.sessions-list and keeps server total for pagination', async () => {
  render(<PPPoE profile="p" activation="a" device={device} back={() => {}} />);
  await screen.findByText('cliente-bloq-01');

  const stateFilter = screen.getByLabelText('Estado');
  fireEvent.change(stateFilter, { target: { value: 'BLOCKED' } });

  await waitFor(() =>
    expect(pppoeAPI.list).toHaveBeenCalledWith(
      'p',
      'a',
      'ccr1',
      'obs-1',
      expect.objectContaining({ state: 'BLOCKED' }),
      '',
    ),
  );
  expect(screen.getByLabelText('40 resultados')).toBeVisible();
});
