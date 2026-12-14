import {
  sessionTable,
  sessionSearch,
} from '../../shared/testing/session-ready';
import { waitForSessionReady } from '../../shared/testing/session-ready';
import {
  act,
  fireEvent,
  render,
  screen,
  waitFor,
} from '@testing-library/react';
import { beforeEach, expect, it, vi } from 'vitest';
import { PPPoE } from '../pages/pppoe-with-link';
import {
  deviceMonitoringAPI as monitoringAPI,
  pppoeAPI as api,
  pppoeReadAPI as readAPI,
  pppoeDiagnosticAPI as diagnosticAPI,
} from '../../platform/wails/presentation';
import type { PPResult, PPRow } from '../../platform/wails/presentation';

import type { Device } from '../../features/equipment/equipment-api';
vi.mock('../../platform/wails/presentation', async () =>
  (await import('../../shared/testing/presentation-mock')).presentationMock({}),
);
const device = {
  id: 'device',
  name: 'Concentrador sintético',
  revision: 2,
  active: true,
  fingerprint: 'pinned',
} as Device;
const obs = {
  observation_id: 'observation-a',
  count: 2,
  provenance: { ended_at: '2026-10-25T00:00:00Z' },
  quality: { status: 'complete' },
};
const rows: PPRow[] = ['row-1', 'row-2'].map((row_id) => ({
  row_id,
  remote_id: row_id,
  session_id: row_id,
  login: 'duplicado',
  address: '198.51.100.1',
  caller_id: '02:00:00:00:00:01',
  uptime: { min: 1000000000, max: 1999999999, known: true },
  duplicates: 2,
}));
const result = (data: PPResult['data'] = { total: 0 }): PPResult => ({
  code: 'OK',
  profile_id: 'company',
  activation_id: 'active',
  data,
});
beforeEach(() => {
  vi.resetAllMocks();
  vi.mocked(monitoringAPI.current).mockResolvedValue(result());
  vi.mocked(readAPI.start).mockResolvedValue({ ...result(), code: 'BUSY' });
  vi.mocked(readAPI.cancel).mockResolvedValue(result());
  vi.mocked(readAPI.cancelOperation).mockResolvedValue(result());
  vi.mocked(readAPI.stop).mockResolvedValue(result());
  vi.mocked(api.groups).mockResolvedValue(result({ groups: [], total: 0 }));
  vi.mocked(diagnosticAPI.current).mockResolvedValue(result());
  vi.mocked(diagnosticAPI.list).mockResolvedValue(result());
  vi.mocked(api.current).mockResolvedValue(result({ current: obs, total: 2 }));
  vi.mocked(api.references).mockResolvedValue(
    result({ references: [], total: 0 }),
  );
  vi.mocked(api.list).mockResolvedValue(result({ rows, total: 2 }));
});

function showPP() {
  return render(
    <PPPoE
      profile="company"
      activation="active"
      device={device}
      back={vi.fn()}
    />,
  );
}
it('shows limitation over last good table and quota cause, local actions remain available', async () => {
  vi.mocked(api.current).mockResolvedValue(
    result({
      current: obs,
      attempt: {
        state: 'SUCCEEDED',
        code: 'OK',
        quality: { status: 'limited', counts_known: true, eligible: 50000 },
      },
      total: 2,
    }),
  );
  vi.mocked(api.start).mockResolvedValue({
    ...result(),
    code: 'LIMIT_EXCEEDED',
    data: undefined,
    error: { reason: 'operation_receipts' },
  });
  render(
    <PPPoE
      profile="company"
      activation="active"
      device={device}
      back={vi.fn()}
    />,
  );
  await screen.findByText(/A tabela continua sendo a última leitura boa/);
  fireEvent.click(screen.getByRole('button', { name: 'Atualizar' }));
  await screen.findByRole('alert');
  expect(screen.getByRole('alert')).toHaveTextContent('2048');
  expect(
    screen.getByRole('button', { name: 'Exportar JSON sanitizado' }),
  ).toBeEnabled();
});
it('ignores late data after unmount/context switch and picker cancellation is neutral', async () => {
  let resolve!: (r: PPResult) => void;
  vi.mocked(api.current).mockReturnValue(
    new Promise((r) => {
      resolve = r;
    }),
  );
  const view = render(
    <PPPoE
      profile="company"
      activation="active"
      device={device}
      back={vi.fn()}
    />,
  );
  view.unmount();
  await act(async () => resolve(result({ current: obs, total: 2 })));
  expect(api.list).not.toHaveBeenCalled();
  expect(api.start).not.toHaveBeenCalled();
});
it('review: failed page is not a successful empty search', async () => {
  vi.mocked(api.list).mockResolvedValue({
    ...result(),
    code: 'SERVICE_UNAVAILABLE',
    data: undefined,
  });
  render(
    <PPPoE
      profile="company"
      activation="active"
      device={device}
      back={vi.fn()}
    />,
  );
  await screen.findByRole('alert');
  expect(screen.queryByText('0 resultados')).not.toBeInTheDocument();
  expect(
    screen.queryByText('Nenhuma sessão corresponde aos filtros.'),
  ).not.toBeInTheDocument();
});
it('review: failed status can recover the existing job without a new collection', async () => {
  vi.mocked(api.start).mockResolvedValue(
    result({
      job: { id: 'recover-job', state: 'RUNNING', code: 'OK' },
      total: 0,
    }),
  );
  vi.mocked(api.status)
    .mockRejectedValueOnce(new Error('transport'))
    .mockResolvedValue(
      result({
        job: { id: 'recover-job', state: 'SUCCEEDED', code: 'OK' },
        total: 0,
      }),
    );
  render(
    <PPPoE
      profile="company"
      activation="active"
      device={device}
      back={vi.fn()}
    />,
  );
  await screen.findAllByText('duplicado');
  fireEvent.click(screen.getByRole('button', { name: 'Atualizar' }));
  await screen.findByRole('alert');
  fireEvent.click(screen.getByRole('button', { name: 'Conferir andamento' }));
  await waitFor(() => expect(api.status).toHaveBeenCalledTimes(2));
  await waitFor(() =>
    expect(screen.queryByRole('alert')).not.toBeInTheDocument(),
  );
  expect(api.start).toHaveBeenCalledTimes(1);
});
it('cancellation of picker stays neutral and restores useful focus', async () => {
  vi.mocked(api.export).mockResolvedValue('EXPORT_CANCELLED');
  showPP();
  await screen.findAllByText('duplicado');
  const search = sessionSearch();
  fireEvent.change(search, { target: { value: 'query' } });
  const clear = screen.getByRole('button', { name: 'Limpar filtros' });
  clear.focus();
  fireEvent.click(clear);
  expect(search).toHaveFocus();
  const exporting = screen.getByRole('button', {
    name: 'Exportar JSON sanitizado',
  });
  exporting.focus();
  fireEvent.click(exporting);
  await waitFor(() => expect(api.export).toHaveBeenCalled());
  await waitFor(() => expect(exporting).toBeEnabled());
  expect(exporting).toHaveFocus();
  expect(screen.queryByRole('alert')).not.toBeInTheDocument();
  expect(api.start).not.toHaveBeenCalled();
});
it('review: initial stored-read failure offers local recovery without collecting', async () => {
  vi.mocked(api.current)
    .mockResolvedValueOnce({
      ...result(),
      code: 'SERVICE_UNAVAILABLE',
      data: undefined,
    })
    .mockResolvedValue(result({ current: obs, total: 2 }));
  render(
    <PPPoE
      profile="company"
      activation="active"
      device={device}
      back={vi.fn()}
    />,
  );
  await screen.findByRole('alert');
  expect(
    screen.queryByText(
      'Nenhuma leitura de sessões disponível. Atualize para consultar este concentrador.',
    ),
  ).not.toBeInTheDocument();
  fireEvent.click(
    screen.getByRole('button', { name: 'Reabrir leitura armazenada' }),
  );
  await screen.findAllByText('duplicado');
  expect(api.current).toHaveBeenCalledTimes(2);
  expect(api.start).not.toHaveBeenCalled();
});
it('exposes the completed result count as an accessible status', async () => {
  render(
    <PPPoE
      profile="company"
      activation="active"
      device={device}
      back={vi.fn()}
    />,
  );
  await screen.findAllByText('duplicado');
  expect(
    screen.getByRole('status', { name: '2 resultados' }),
  ).toHaveAccessibleName('2 resultados');
});
it('fields, offline reason and previous page use stored data', async () => {
  const clock = vi
    .spyOn(Date, 'now')
    .mockReturnValue(Date.parse('2026-10-26T12:02:30Z'));
  const offline = {
    ...rows[0],
    state: 'OFFLINE',
    absent_start: '2026-10-26T12:00:00Z',
    absent_end: '2026-10-26T12:01:00Z',
  };
  vi.mocked(api.list).mockImplementation(async (_p, _a, _d, _o, _q, c) =>
    result({
      rows: c ? [rows[1]] : [offline],
      total: 51,
      next_cursor: c ? undefined : 'second',
    }),
  );
  vi.mocked(api.detail).mockResolvedValue(
    result({ rows: [offline], total: 1 }),
  );
  showPP();
  await screen.findByRole('cell', { name: /^OFFLINE/ });
  fireEvent.click(screen.getByRole('button', { name: 'Colunas' }));
  fireEvent.click(screen.getByRole('checkbox', { name: 'Conectado há' }));
  expect(
    screen.getByRole('columnheader', { name: 'Conectado há' }),
  ).toBeInTheDocument();
  fireEvent.click(sessionTable().getByRole('button', { name: 'Próxima' }));
  await sessionTable().findByRole('button', { name: 'Anterior' });
  expect(vi.mocked(api.list).mock.calls.at(-1)?.[5]).toBe('second');
  await screen.findByRole('cell', { name: 'ONLINE' });
  fireEvent.click(sessionTable().getByRole('button', { name: 'Anterior' }));
  await screen.findByRole('cell', { name: /^OFFLINE/ });
  expect(vi.mocked(api.list).mock.calls.at(-1)?.[5]).toBe('');
  fireEvent.click(
    screen.getByRole('button', { name: 'Detalhar duplicado row-1' }),
  );
  await waitForSessionReady();
  fireEvent.click(await screen.findByRole('tab', { name: 'Resumo' }));
  await screen.findByText('Sem leitura: sessão OFFLINE');
  expect(screen.getByText('Caller ID').nextElementSibling).toHaveTextContent(
    '02:00:00:00:00:01',
  );
  expect(screen.getByText('Offline desde (intervalo)')).toBeInTheDocument();
  expect(
    screen.getByText('Duração da última sessão').nextElementSibling,
  ).toHaveTextContent('1 s');
  expect(screen.getByText('Há quanto tempo (pelo menos)')).toBeInTheDocument();
  expect(screen.getAllByText(/1 min 30 s/).length).toBeGreaterThanOrEqual(1);
  clock.mockRestore();
  expect(
    screen.queryByRole('button', { name: 'Ping pelo concentrador' }),
  ).not.toBeInTheDocument();
  expect(
    screen.queryByText(/Identidade local da linha/),
  ).not.toBeInTheDocument();
  expect(diagnosticAPI.ping).not.toHaveBeenCalled();
});
