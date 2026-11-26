import { RadioModes } from '../../features/equipment/radio-contract';
import type { PPRow } from '../../platform/wails/presentation';
import { createRef } from 'react';
import {
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from '@testing-library/react';
import { beforeEach, expect, it, vi } from 'vitest';
import { PPPoESessionDetail } from '../../features/pppoe/pppoe-session-screen';
import {
  deviceLogAPI,
  pppoeAPI,
  pppoeDiagnosticAPI,
  pppoeReadAPI,
  radioAPI,
} from '../../platform/wails/presentation';
import type { Device } from '../../features/equipment/equipment-api';
import type { PPObservation } from '../../platform/wails/pppoe-types';

vi.mock('../../platform/wails/presentation', async (importOriginal) =>
  (await import('../../shared/testing/presentation-mock')).presentationMock(
    {},
    Object.fromEntries(
      Object.entries(
        await importOriginal<Record<string, Record<string, unknown>>>(),
      ).filter(
        ([name]) =>
          ![
            'deviceLogAPI',
            'pppoeAPI',
            'pppoeDiagnosticAPI',
            'pppoeReadAPI',
            'radioAPI',
          ].includes(name),
      ),
    ),
  ),
);
const response = (data: object = {}) => ({
  code: 'OK',
  profile_id: 'company',
  activation_id: 'active',
  data: { total: 0, ...data },
});
const device = {
  id: 'router-fixture',
  name: 'Concentrador sintético',
  revision: 1,
  active: true,
  fingerprint: 'pinned',
} as Device;
const selected = {
  row_id: 'row-fixture',
  login: 'usuario sintético',
  state: 'ONLINE',
  address: '192.0.2.10',
  uptime: { known: true, min: 1, max: 1 },
} as PPRow;
const current = {
  observation_id: 'obs-fixture',
  provenance: { ended_at: '2026-11-06T00:00:00Z' },
  context_omitted: true,
} as PPObservation;
function renderInformation() {
  render(
    <PPPoESessionDetail
      selected={selected}
      current={current}
      detailHeadingRef={createRef()}
      detailTab="information"
      setDetailTab={() => {}}
      profile="company"
      activation="active"
      device={device}
      disabled={false}
      detailIntentRef={{ current: 0 }}
      detailTriggerRef={{ current: null }}
      select={() => {}}
      back={() => {}}
    />,
  );
}
beforeEach(() => {
  vi.resetAllMocks();
  vi.mocked(deviceLogAPI.list).mockResolvedValue(
    response({ rows: [], total: 0 }) as never,
  );
  vi.mocked(pppoeAPI.history).mockResolvedValue(
    response({ history: [], total: 0 }) as never,
  );
  vi.mocked(radioAPI.link).mockResolvedValue(response() as never);
  vi.mocked(pppoeDiagnosticAPI.current).mockResolvedValue(response() as never);
  vi.mocked(pppoeDiagnosticAPI.list).mockResolvedValue(response() as never);
  vi.mocked(pppoeDiagnosticAPI.cancel).mockResolvedValue(response() as never);
  vi.mocked(pppoeReadAPI.cancel).mockResolvedValue(response() as never);
  vi.mocked(pppoeReadAPI.cancelOperation).mockResolvedValue(
    response() as never,
  );
});
it('reopens stored ping and cancels the exact terminal after an uncertain poll', async () => {
  vi.mocked(pppoeReadAPI.start).mockImplementation(
    async (...args) =>
      response({ job: { id: args[4], state: 'RUNNING', code: 'OK' } }) as never,
  );
  vi.mocked(pppoeReadAPI.status).mockImplementation(async (_p, _a, job) => {
    if (job === 'ping-window') throw new Error('synthetic status');
    return response({
      job: { id: job, state: 'SUCCEEDED', code: 'OK' },
    }) as never;
  });
  vi.mocked(pppoeDiagnosticAPI.current).mockResolvedValue(
    response({
      diagnostic: {
        diagnostic_id: 'diag-ping',
        source_observation: 'obs-fixture',
        source_row: 'row-fixture',
        provenance: { ended_at: '2026-11-06T00:00:00Z' },
      },
    }) as never,
  );
  renderInformation();
  fireEvent.click(
    await screen.findByRole('button', { name: 'Reabrir sondagem armazenada' }),
  );
  await waitFor(() =>
    expect(pppoeDiagnosticAPI.current).toHaveBeenCalledTimes(2),
  );
  fireEvent.click(
    screen.getByRole('button', { name: 'Ping pelo concentrador' }),
  );
  const dialog = await screen.findByRole('dialog');
  await waitFor(() =>
    expect(pppoeReadAPI.start).toHaveBeenCalledWith(
      'company',
      'active',
      'router-fixture',
      expect.any(String),
      'ping-window',
      'obs-fixture',
      ['row-fixture'],
      1,
    ),
  );
  await within(dialog).findByRole('alert');
  expect(
    vi
      .mocked(pppoeReadAPI.status)
      .mock.calls.filter((args) => args[2] === 'ping-window'),
  ).toHaveLength(1);
  fireEvent.click(screen.getByRole('button', { name: 'Fechar' }));
  await waitFor(() =>
    expect(pppoeReadAPI.cancel).toHaveBeenCalledWith(
      'company',
      'active',
      'ping-window',
    ),
  );
  expect(pppoeDiagnosticAPI.ping).not.toHaveBeenCalled();
});

it('loads PPP log table automatically and starts secret evidence from the session screen', async () => {
  vi.mocked(pppoeReadAPI.start).mockImplementation(
    async (...args) =>
      response({
        job: { id: `job-${args[4]}`, state: 'RUNNING', code: 'OK' },
      }) as never,
  );
  vi.mocked(pppoeReadAPI.status).mockImplementation(
    async (_p, _a, id) =>
      response({ job: { id, state: 'RUNNING', code: 'OK' } }) as never,
  );
  renderInformation();
  await waitFor(() =>
    expect(deviceLogAPI.list).toHaveBeenCalledWith('company', 'active', {
      device_id: 'router-fixture',
      category: 'ppp',
      login: 'usuario sintético',
      period: '7d',
      limit: 100,
    }),
  );
  expect(
    screen.queryByRole('button', { name: 'Log PPP' }),
  ).not.toBeInTheDocument();
  fireEvent.click(
    screen.getByRole('button', { name: 'Ver evidência do secret' }),
  );
  await waitFor(() =>
    expect(
      vi
        .mocked(pppoeReadAPI.start)
        .mock.calls.filter((args) => args[4] !== RadioModes.live),
    ).toHaveLength(1),
  );
  const calls = vi
    .mocked(pppoeReadAPI.start)
    .mock.calls.filter((args) => args[4] !== RadioModes.live);
  expect(calls.map((args) => args.slice(4, 8))).toEqual([
    ['secret', 'obs-fixture', ['row-fixture'], 1],
  ]);
});
