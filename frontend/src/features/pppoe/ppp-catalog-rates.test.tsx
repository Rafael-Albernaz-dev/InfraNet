import { act, cleanup, render, screen, within } from '@testing-library/react';
import { afterEach, expect, it, vi } from 'vitest';
import { RadioModes } from '../equipment/radio-contract';
import { PPPCatalogPanel } from './ppp-catalog-panel';
import {
  equipmentAPI,
  pppCatalogAPI,
  pppoeReadAPI,
  type PPResult,
} from '../../platform/wails/presentation';

vi.mock('../../platform/wails/presentation', async () =>
  (await import('../../shared/testing/presentation-mock')).presentationMock(),
);

afterEach(() => {
  cleanup();
  localStorage.clear();
  vi.useRealTimers();
  vi.resetAllMocks();
});

const scope = { profile_id: 'p', activation_id: 'a' };
function page(observation: string): PPResult {
  return {
    code: 'OK',
    ...scope,
    data: {
      total: 1,
      entries: [
        {
          id: 'row',
          kind: 'session',
          device_id: 'd',
          concentrator: 'Lab',
          name: 'fixture',
          observation_id: observation,
          client: 'Assinante teste',
          profile: 'Plano teste',
          online: 1,
          registrations: 0,
          session: {
            row_id: 'row',
            remote_id: '*1',
            session_id: 'sid',
            login: 'fixture',
            address: '192.0.2.1',
            caller_id: '02:00:00:00:00:01',
            duplicates: 1,
            state: 'ONLINE',
            uptime: { known: true, min: 1, max: 1 },
            download: { min: 1000, max: 1000 },
            upload: { min: 500, max: 500 },
          },
        },
      ],
    },
  };
}

function live(download: number, upload: number): PPResult {
  return {
    code: 'OK',
    ...scope,
    data: {
      total: 1,
      job: { id: 'job', state: 'RUNNING', code: 'OK' },
      read: {
        scope: RadioModes.live,
        ended_at: new Date().toISOString(),
        rows: [
          {
            kind: 'session',
            row_id: 'row',
            download: { min: download, max: download },
            upload: { min: upload, max: upload },
          },
        ],
      } as NonNullable<PPResult['data']>['read'],
    },
  };
}

function cellsByColumn() {
  const table = within(screen.getByRole('table', { name: 'Sessões PPPoE' }));
  const headers = table.getAllByRole('columnheader');
  const cells = within(
    table.getByRole('row', { name: /fixture/ }),
  ).getAllByRole('cell');
  expect(cells).toHaveLength(headers.length);
  return Object.fromEntries(
    headers.map((header, i) => [
      header.getAttribute('data-column'),
      cells[i].textContent,
    ]),
  );
}

it('keeps the Enlace VLAN list visible until the new activation returns its rows', async () => {
  const catalog = (activation_id: string, name: string): PPResult => ({
    code: 'OK',
    ...scope,
    activation_id,
    data: {
      total: 1,
      entries: [
        {
          id: 'entry',
          kind: 'server',
          device_id: 'd',
          concentrator: 'Lab',
          name,
          online: 1,
          registrations: 0,
        },
      ],
    },
  });
  const panel = (activation: string) => (
    <PPPCatalogPanel
      profile="p"
      activation={activation}
      device="d"
      screen="servers"
      linkageOnly
    />
  );
  vi.mocked(pppCatalogAPI.list).mockResolvedValueOnce(
    catalog('a', 'VLAN anterior'),
  );
  const view = render(panel('a'));
  expect(await screen.findByText('VLAN anterior')).toBeVisible();
  let resolve!: (result: PPResult) => void;
  vi.mocked(pppCatalogAPI.list).mockReturnValue(
    new Promise((done) => {
      resolve = done;
    }),
  );
  view.rerender(panel('after-restart'));
  expect(screen.getByText('VLAN anterior')).toBeVisible();
  expect(screen.queryByLabelText('Carregando')).toBeNull();
  await act(async () => resolve(catalog('after-restart', 'VLAN atual')));
  expect(screen.getByText('VLAN atual')).toBeVisible();
  expect(screen.queryByText('VLAN anterior')).toBeNull();
});

it.each(['OBSERVATION_UNAVAILABLE', 'OBSERVATION_INCOMPATIBLE'])(
  'aligns visible PPP cells and applies new IPC rates after %s and rollover',
  async (code) => {
    vi.useFakeTimers();
    vi.mocked(pppCatalogAPI.list).mockResolvedValue(page('old'));
    vi.mocked(equipmentAPI.get).mockResolvedValue({
      code: 'OK',
      ...scope,
      data: { device: { id: 'd', revision: 1 } },
    } as Awaited<ReturnType<typeof equipmentAPI.get>>);
    vi.mocked(pppoeReadAPI.start)
      .mockResolvedValueOnce({ code, ...scope })
      .mockResolvedValue({
        code: 'OK',
        ...scope,
        data: { total: 0, job: { id: 'job', state: 'RUNNING', code: 'OK' } },
      });
    vi.mocked(pppoeReadAPI.cancel).mockResolvedValue({ code: 'OK', ...scope });
    vi.mocked(pppoeReadAPI.status).mockImplementation(async () =>
      live(2e6, 1e6),
    );

    await act(async () => {
      render(<PPPCatalogPanel profile="p" activation="a" screen="sessions" />);
    });
    const controls = screen.getByRole('button', { name: 'Colunas' });
    await act(async () => controls.click());
    for (const name of ['Cliente', 'Plano', 'Caller ID']) {
      await act(async () => screen.getByRole('checkbox', { name }).click());
    }
    const downloadHeader = within(
      screen.getByRole('table', { name: 'Sessões PPPoE' }),
    ).getByRole('button', { name: 'Download' });
    await act(async () => downloadHeader.click());
    const saved = cellsByColumn();
    expect(saved).not.toHaveProperty('client');
    expect(saved).not.toHaveProperty('profile');
    expect(saved).toMatchObject({
      address: '192.0.2.1',
      caller_id: '02:00:00:00:00:01',
      download: '1 Kbps',
    });

    vi.mocked(pppCatalogAPI.list).mockResolvedValue(page('new'));
    await act(async () => vi.advanceTimersByTimeAsync(5000));
    expect(cellsByColumn()).toMatchObject({
      download: '2 Mbps',
      upload: '1 Mbps',
    });
    vi.mocked(pppoeReadAPI.status).mockImplementation(async () =>
      live(4e6, 3e6),
    );
    await act(async () => vi.advanceTimersByTimeAsync(2000));
    expect(cellsByColumn()).toMatchObject({
      download: '4 Mbps',
      upload: '3 Mbps',
    });
  },
);
