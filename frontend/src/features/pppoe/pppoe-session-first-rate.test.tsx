import { act, render, screen, within } from '@testing-library/react';
import { createRef } from 'react';
import { expect, it, vi } from 'vitest';
import { PPPoESessionDetail } from './pppoe-session-screen';
import { RadioModes } from '../equipment/radio-contract';
import type { Device } from '../equipment/equipment-api';
import type {
  PPObservation,
  PPResult,
  PPRow,
} from '../../platform/wails/pppoe-types';

const api = vi.hoisted(() => ({
  start: vi.fn(),
  status: vi.fn(),
  cancel: vi.fn(),
}));

vi.mock('../../platform/wails/presentation', async () =>
  (await import('../../shared/testing/presentation-mock')).presentationMock({
    pppoeReadAPI: api,
  }),
);

const device = { id: 'router', name: 'Concentrador', revision: 1 } as Device;
const current = {
  observation_id: 'observation',
  provenance: { ended_at: '2026-11-30T11:00:00Z' },
} as PPObservation;
const selected = {
  row_id: 'session',
  login: 'synthetic',
  state: 'ONLINE',
  uptime: { known: true, min: 1, max: 1 },
} as PPRow;

function detail() {
  return (
    <PPPoESessionDetail
      selected={selected}
      current={current}
      detailHeadingRef={createRef()}
      detailTab="information"
      setDetailTab={() => {}}
      profile="p"
      activation="a"
      device={device}
      disabled={false}
      detailIntentRef={{ current: 0 }}
      detailTriggerRef={{ current: null }}
      select={() => {}}
      back={() => {}}
    />
  );
}

it('shows the first live rate on two successive opens after the previous sampler releases the device', async () => {
  vi.useFakeTimers();
  const scope = { profile_id: 'p', activation_id: 'a' };
  const job = { id: 'job-1', state: 'RUNNING', code: 'OK' };
  const started = { ...scope, code: 'OK', data: { job } };
  const sample = {
    ...started,
    data: {
      job,
      read: {
        scope: RadioModes.live,
        ended_at: '2026-11-30T11:00:01Z',
        rows: [
          {
            row_id: selected.row_id,
            download: { min: 2e6, max: 2e6 },
            upload: { min: 1e6, max: 1e6 },
          },
        ],
      },
    },
  };
  api.status.mockResolvedValue(sample);
  api.cancel.mockResolvedValue({ ...scope, code: 'OK' } satisfies PPResult);
  try {
    for (let opening = 0; opening < 2; opening++) {
      api.start
        .mockResolvedValueOnce({ ...scope, code: 'BUSY' })
        .mockResolvedValueOnce(started);
      const view = render(detail());
      await act(async () => {
        await vi.advanceTimersByTimeAsync(1500);
      });
      const badge = screen.getByRole('group', {
        name: 'Tráfego ao vivo da sessão',
      });
      expect(within(badge).getByText('2 Mbps')).toBeVisible();
      expect(within(badge).getByText('1 Mbps')).toBeVisible();
      view.unmount();
    }
    expect(api.start).toHaveBeenCalledTimes(4);
  } finally {
    vi.useRealTimers();
  }
});
