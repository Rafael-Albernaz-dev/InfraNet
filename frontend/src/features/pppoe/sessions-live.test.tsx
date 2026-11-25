import {
  render,
  screen,
  within,
  waitFor,
  fireEvent,
} from '@testing-library/react';
import { expect, it, vi, beforeEach } from 'vitest';
import { PPPoESessionsTable } from './pppoe-sessions-view';
import type { PPRow } from '../../platform/wails/pppoe-types';
import type { Device } from '../equipment/equipment-api';
import { RadioModes } from '../equipment/radio-contract';
const calls = vi.hoisted(() => ({
  start: vi.fn(),
  status: vi.fn(),
  cancel: vi.fn(),
  cancelOperation: vi.fn(),
}));
vi.mock('../../platform/wails/presentation', async () =>
  (await import('../../shared/testing/presentation-mock')).presentationMock({
    pppoeReadAPI: calls,
  }),
);
beforeEach(() => {
  vi.clearAllMocks();
});

const row = (i: number): PPRow => ({
  row_id: `r${i}`,
  remote_id: `*${i}`,
  session_id: `s${i}`,
  login: `fixture-${i}`,
  address: '192.0.2.1',
  caller_id: '02:00:00:00:00:01',
  uptime: { known: true, min: 1e12, max: 1e12 },
  duplicates: 1,
});
it('shows missing rates for OFFLINE even if its saved observation has numeric rates', () => {
  render(
    <PPPoESessionsTable
      rows={[
        {
          ...row(0),
          state: 'OFFLINE',
          download: { min: 0, max: 0 },
          upload: { min: 9e6, max: 9e6 },
        },
      ]}
      onDetail={() => {}}
    />,
  );
  const cells = within(
    screen.getByRole('row', { name: /fixture-0/ }),
  ).getAllByRole('cell');
  const headers = within(screen.getByRole('table', { name: 'Sessões PPPoE' }))
    .getAllByRole('columnheader')
    .map((h) => h.textContent);
  expect(cells[headers.indexOf('Download')]).toHaveTextContent('—');
  expect(cells[headers.indexOf('Upload')]).toHaveTextContent('—');
});
it('starts one live read for only the fifty visible ONLINE rows and cancels on leaving', async () => {
  calls.start.mockResolvedValue({
    code: 'OK',
    profile_id: 'p',
    activation_id: 'a',
    data: { job: { id: 'job', state: 'RUNNING', code: 'OK' } },
  });
  calls.status.mockImplementation(() => new Promise(() => {}));
  calls.cancel.mockResolvedValue({ code: 'OK' });
  calls.cancelOperation.mockResolvedValue({ code: 'OK' });
  const rows = Array.from({ length: 50 }, (_, i) => row(i));
  const view = render(
    <PPPoESessionsTable
      rows={rows}
      device={{ id: 'd', revision: 1 } as Device}
      profile="p"
      activation="a"
      observation="o"
      onDetail={() => {}}
    />,
  );
  await waitFor(() => expect(calls.start).toHaveBeenCalledTimes(1));
  expect(calls.start.mock.calls[0][4]).toBe('live');
  expect(calls.start.mock.calls[0][6]).toEqual(rows.map((r) => r.row_id));
  await waitFor(() => expect(calls.status).toHaveBeenCalledTimes(1));
  view.unmount();
  await waitFor(() =>
    expect(calls.cancel).toHaveBeenCalledWith('p', 'a', 'job'),
  );
  expect(calls.start).toHaveBeenCalledTimes(1);
});

it('keeps the live sampler mounted across new 60s observations, preserves rates, and opens on any cell', async () => {
  calls.start.mockResolvedValue({
    code: 'OK',
    profile_id: 'p',
    activation_id: 'a',
    data: { job: { id: 'job-1', state: 'RUNNING', code: 'OK' } },
  });
  calls.status.mockResolvedValue({
    code: 'OK',
    profile_id: 'p',
    activation_id: 'a',
    data: {
      job: { id: 'job-1', state: 'RUNNING', code: 'OK' },
      read: {
        scope: RadioModes.live,
        ended_at: '2026-11-17T16:00:02Z',
        rows: [
          {
            kind: 'session',
            row_id: 'r0',
            login: 'fixture-0',
            download: { min: 2_000_000, max: 2_000_000 },
            upload: { min: 1_000_000, max: 1_000_000 },
          },
        ],
      },
    },
  });
  calls.cancel.mockResolvedValue({ code: 'OK' });
  calls.cancelOperation.mockResolvedValue({ code: 'OK' });
  const onDetail = vi.fn();
  const baseRows = [row(0), row(1)];
  const view = render(
    <PPPoESessionsTable
      rows={baseRows}
      device={{ id: 'd', revision: 1 } as Device}
      profile="p"
      activation="a"
      observation="obs-1"
      onDetail={onDetail}
    />,
  );
  await waitFor(() => expect(screen.getByText('2 Mbps')).toBeVisible());
  view.rerender(
    <PPPoESessionsTable
      rows={baseRows}
      device={{ id: 'd', revision: 1 } as Device}
      profile="p"
      activation="a"
      observation="obs-2"
      onDetail={onDetail}
    />,
  );
  expect(calls.start).toHaveBeenCalledTimes(1);
  expect(calls.cancel).not.toHaveBeenCalled();
  expect(screen.getByText('2 Mbps')).toBeVisible();
  fireEvent.doubleClick(screen.getAllByText('192.0.2.1')[0]);
  expect(onDetail).toHaveBeenCalledWith(
    expect.objectContaining({ row_id: 'r0', login: 'fixture-0' }),
    expect.any(HTMLElement),
  );
  expect(screen.getByText(/Abrindo…/)).toBeVisible();
});

it('shows instantaneous rate without range in the rate column', () => {
  render(
    <PPPoESessionsTable
      rows={[
        {
          ...row(0),
          download: { min: 4_260_000, max: 7_120_000 },
          upload: { min: 1_000_000, max: 2_000_000 },
        },
      ]}
      onDetail={() => {}}
    />,
  );
  expect(screen.getByText('5,69 Mbps')).toBeVisible();
  expect(screen.getByText('1,5 Mbps')).toBeVisible();
  expect(screen.queryByText(/4,26–7,12/)).toBeNull();
});
