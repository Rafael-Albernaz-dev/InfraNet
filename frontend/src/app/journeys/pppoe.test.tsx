import { useState } from 'react';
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
  SessionRoute,
  type SessionRouteTarget,
} from '../../features/equipment/session-navigation';
import {
  deviceMonitoringAPI as monitoringAPI,
  pppoeAPI as api,
  pppoeReadAPI as readAPI,
  pppoeDiagnosticAPI as diagnosticAPI,
} from '../../platform/wails/presentation';
import type { PPResult, PPRow } from '../../platform/wails/presentation';

import type { Device } from '../../features/equipment/equipment-api';
import { deferred } from '../../shared/testing/deferred';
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
const rows: PPRow[] = ['row-1', 'row-2'].map((row_id, idx) => ({
  row_id,
  remote_id: row_id,
  session_id: row_id,
  login: 'duplicado',
  address: `198.51.100.${idx + 1}`,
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
  localStorage.clear();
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
function TestPPPoEShell() {
  const [target, setTarget] = useState<SessionRouteTarget>();
  return (
    <SessionRoute.Provider
      value={{
        active: Boolean(target),
        target,
        open: (next) => setTarget(next),
        back: () => setTarget(undefined),
        leave: () => setTarget(undefined),
      }}
    >
      <button
        type="button"
        aria-label="Voltar"
        onClick={() => setTarget(undefined)}
      >
        ←
      </button>
      <PPPoE
        profile="company"
        activation="active"
        device={device}
        back={vi.fn()}
      />
    </SessionRoute.Provider>
  );
}
function showPP() {
  return render(<TestPPPoEShell />);
}
it('budget-omitted context preserves sessions, explains detail and avoids unknown groups', async () => {
  vi.mocked(api.current).mockResolvedValue(
    result({ current: { ...obs, context_omitted: true }, total: 2 }),
  );
  vi.mocked(api.detail).mockResolvedValue(
    result({ rows: [rows[0]], total: 1 }),
  );
  render(
    <PPPoE
      profile="company"
      activation="active"
      device={device}
      back={vi.fn()}
    />,
  );
  await screen.findByText(
    'Contexto não incluído por limite. As sessões e seus estados foram preservados.',
  );
  expect(
    await screen.findAllByRole('button', { name: /^Detalhar duplicado/ }),
  ).toHaveLength(2);
  expect(api.groups).not.toHaveBeenCalled();
  expect(screen.queryByText('Não associado')).not.toBeInTheDocument();
  fireEvent.click(
    screen.getByRole('button', { name: 'Detalhar duplicado row-1' }),
  );
  await waitForSessionReady();
  fireEvent.click(await screen.findByRole('tab', { name: 'Resumo' }));
  await screen.findByText(
    'Contexto não incluído por limite. VLAN, IPv6 e plano indisponíveis nesta leitura.',
  );
  expect(
    screen.queryByText(
      'Túnel: não associado. Dados de VLAN, IPv6 e plano indisponíveis.',
    ),
  ).not.toBeInTheDocument();
  expect(api.start).not.toHaveBeenCalled();
});
it.each(['success', 'error', 'reject'] as const)(
  'A-H01: late detail %s cannot restore a filtered intent or steal focus',
  async (kind) => {
    const old = deferred<PPResult>();
    vi.mocked(api.detail).mockReturnValueOnce(old.promise);
    showPP();
    const trigger = await screen.findByRole('button', {
      name: 'Detalhar duplicado row-1',
    });
    trigger.focus();
    fireEvent.click(trigger);
    fireEvent.click(screen.getByRole('button', { name: 'Voltar' }));
    const search = sessionSearch();
    search.focus();
    fireEvent.change(search, { target: { value: 'nova intenção' } });
    await waitFor(() =>
      expect(vi.mocked(api.list).mock.calls.at(-1)?.[4]?.search).toBe(
        'nova intenção',
      ),
    );
    await act(async () => {
      if (kind === 'reject') old.reject(new Error('old transport'));
      else
        old.resolve(
          kind === 'success'
            ? result({ rows: [rows[0]], total: 1 })
            : { ...result(), code: 'OBSERVATION_UNAVAILABLE' },
        );
    });
    expect(
      screen.queryByRole('region', { name: 'Detalhes da sessão' }),
    ).not.toBeInTheDocument();
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();
    expect(search).toHaveFocus();
  },
);
it('A-H01: returning and changing the filter invalidates a pending detail, while a fresh detail still works', async () => {
  const old = deferred<PPResult>();
  vi.mocked(api.detail)
    .mockResolvedValueOnce(result({ rows: [rows[0]], total: 1 }))
    .mockReturnValueOnce(old.promise)
    .mockResolvedValue(result({ rows: [rows[1]], total: 1 }));
  showPP();
  fireEvent.click(
    await screen.findByRole('button', { name: 'Detalhar duplicado row-1' }),
  );
  await waitForSessionReady();
  fireEvent.click(screen.getByRole('button', { name: 'Voltar' }));
  fireEvent.click(
    screen.getByRole('button', { name: 'Detalhar duplicado row-2' }),
  );
  fireEvent.click(screen.getByRole('button', { name: 'Voltar' }));
  fireEvent.change(sessionSearch(), {
    target: { value: 'nova intenção' },
  });
  await act(async () => old.resolve(result({ rows: [rows[1]], total: 1 })));
  expect(
    screen.queryByRole('region', { name: 'Detalhes da sessão' }),
  ).not.toBeInTheDocument();
  fireEvent.click(
    screen.getByRole('button', { name: 'Detalhar duplicado row-2' }),
  );
  await waitForSessionReady();
  fireEvent.click(await screen.findByRole('tab', { name: 'Resumo' }));
  expect(await waitForSessionReady()).toHaveTextContent('198.51.100.2');
});
it.each(['loading', 'reject'] as const)(
  'A-H02: %s page cannot retain a sessions count or actionable cursor',
  async (phase) => {
    vi.mocked(api.list).mockResolvedValueOnce(
      result({ rows, total: 51, next_cursor: 'old-cursor' }),
    );
    showPP();
    await sessionTable().findByRole('button', { name: 'Próxima' });
    const page = deferred<PPResult>();
    vi.mocked(api.list).mockReturnValueOnce(page.promise);
    fireEvent.change(sessionSearch(), {
      target: { value: 'next' },
    });
    await screen.findByText('Carregando página armazenada…');
    if (phase === 'reject')
      await act(async () => page.reject(new Error('transport')));
    expect(
      sessionTable().queryByRole('button', { name: 'Próxima' }),
    ).not.toBeInTheDocument();
    expect(
      screen.queryByRole('status', { name: '17 resultados' }),
    ).not.toBeInTheDocument();
  },
);
it('A-H01: returning to the list and clearing filters keeps focus on search', async () => {
  vi.mocked(api.detail).mockResolvedValue(
    result({ rows: [rows[0]], total: 1 }),
  );
  showPP();
  const search = await screen.findByLabelText('Buscar em todas as colunas');
  fireEvent.change(search, { target: { value: 'duplicado' } });
  fireEvent.click(
    await screen.findByRole('button', { name: 'Detalhar duplicado row-1' }),
  );
  await waitForSessionReady();
  fireEvent.click(screen.getByRole('button', { name: 'Voltar' }));
  await act(async () =>
    fireEvent.click(screen.getByRole('button', { name: 'Limpar filtros' })),
  );
  expect(
    screen.queryByRole('region', { name: 'Detalhes da sessão' }),
  ).not.toBeInTheDocument();
  expect(sessionSearch()).toHaveFocus();
});
it('A-H01: newer detail wins when two queries resolve in reverse order', async () => {
  const first = deferred<PPResult>(),
    second = deferred<PPResult>();
  vi.mocked(api.detail)
    .mockReturnValueOnce(first.promise)
    .mockReturnValueOnce(second.promise);
  showPP();
  fireEvent.click(
    await screen.findByRole('button', { name: 'Detalhar duplicado row-1' }),
  );
  fireEvent.click(screen.getByRole('button', { name: 'Voltar' }));
  fireEvent.click(
    screen.getByRole('button', { name: 'Detalhar duplicado row-2' }),
  );
  await act(async () => second.resolve(result({ rows: [rows[1]], total: 1 })));
  await waitForSessionReady();
  fireEvent.click(await screen.findByRole('tab', { name: 'Resumo' }));
  expect(
    screen.getByRole('region', { name: 'Detalhes da sessão' }),
  ).toHaveTextContent('198.51.100.2');
  await act(async () => first.resolve(result({ rows: [rows[0]], total: 1 })));
  expect(
    screen.getByRole('region', { name: 'Detalhes da sessão' }),
  ).toHaveTextContent('198.51.100.2');
});
it('opens stored reading without collection and preserves duplicate rows', async () => {
  render(
    <PPPoE
      profile="company"
      activation="active"
      device={device}
      back={vi.fn()}
    />,
  );
  await screen.findAllByText('duplicado');
  expect(screen.getAllByText('duplicado')).toHaveLength(2);
  expect(api.start).not.toHaveBeenCalled();
  expect(screen.getAllByRole('button', { name: 'Atualizar' })).toHaveLength(1);
});
it('filters and recovers locally, keeps page and detail IDs immutable', async () => {
  vi.mocked(api.list).mockResolvedValue(
    result({ rows, total: 51, next_cursor: 'signed-page' }),
  );
  vi.mocked(api.detail).mockResolvedValue(
    result({ rows: [rows[1]], total: 1 }),
  );
  showPP();
  await screen.findAllByText('duplicado');
  fireEvent.click(
    screen.getByRole('button', { name: 'Detalhar duplicado row-2' }),
  );
  await waitForSessionReady();
  expect(api.detail).toHaveBeenCalledWith(
    'company',
    'active',
    'device',
    'observation-a',
    'row-2',
  );
  fireEvent.click(screen.getByRole('button', { name: 'Voltar' }));
  fireEvent.click(sessionTable().getByRole('button', { name: 'Próxima' }));
  await waitFor(() =>
    expect(vi.mocked(api.list).mock.calls.at(-1)?.at(-1)).toBe('signed-page'),
  );
  vi.mocked(api.list).mockResolvedValue(result({ rows: [], total: 0 }));
  fireEvent.change(sessionSearch(), {
    target: { value: 'sem resultado' },
  });
  await screen.findByText('Nenhuma sessão corresponde aos filtros.');
  expect(
    screen.getAllByRole('button', { name: 'Limpar filtros' }),
  ).toHaveLength(1);
  fireEvent.click(screen.getByRole('button', { name: 'Limpar filtros' }));
  await waitFor(() => expect(sessionSearch()).toHaveValue(''));
  expect(api.start).not.toHaveBeenCalled();
});
