import { useState } from 'react';
import { pppCatalogAPI } from '../../platform/wails/presentation';
import { waitForSessionReady } from '../../shared/testing/session-ready';
import {
  fireEvent,
  render,
  screen,
  waitFor,
  within,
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
it('stable context shows negotiated IPv6 and unavailable fields without invented zero', async () => {
  const detail = {
    ...rows[0],
    context: {
      association: 'associated',
      service: 'service',
      vlan: 100,
      ipv6: true,
      pd_status: 'none',
      profile: 'local-profile',
      secret_state: 'active',
      upload_limit: '5000000',
      download_limit: '10000000',
    },
  };
  vi.mocked(api.detail).mockResolvedValue(result({ rows: [detail], total: 1 }));
  vi.mocked(api.groups).mockResolvedValue(
    result({ groups: [{ service: 'service', vlan: 100, count: 2 }], total: 1 }),
  );
  vi.mocked(pppCatalogAPI.list).mockResolvedValue(
    result({
      entries: [
        {
          id: 'server',
          kind: 'server',
          name: 'service',
          service: 'service',
          device_id: 'device',
          concentrator: 'Fixture',
          interface: 'vlan100',
          vlan: 100,
          online: 2,
          registrations: 0,
          disabled: false,
          invalid: false,
        },
      ],
      options: {},
      catalog_dates: { device: new Date().toISOString() },
      total: 1,
    }),
  );
  showPP();
  fireEvent.click(
    await screen.findByRole('button', { name: 'Detalhar duplicado row-1' }),
  );
  await waitForSessionReady();
  fireEvent.click(await screen.findByRole('tab', { name: 'Resumo' }));
  fireEvent.click(screen.getByText(/Mais informações/));
  expect(await screen.findByText('Sim')).toBeInTheDocument();
  expect(screen.getByText('Sem prefixo delegado')).toBeInTheDocument();
  expect(
    screen
      .getAllByText('10 Mbps / 5 Mbps')
      .find((element) => element.closest('.kv')),
  ).toBeVisible();
  fireEvent.click(screen.getByRole('button', { name: 'Voltar' }));
  fireEvent.click(screen.getByRole('tab', { name: 'Servidores PPPoE' }));
  const server = (await screen.findByRole('cell', { name: 'service' })).closest(
    'tr',
  )!;
  expect(within(server).getByRole('cell', { name: '2' })).toBeVisible();
  expect(within(server).getByRole('cell', { name: '100' })).toBeVisible();
  expect(
    within(server).queryByRole('cell', { name: '0' }),
  ).not.toBeInTheDocument();
});
it.each([
  ['ambiguous', 'Vários secrets locais ativos: perfil ambíguo'],
  ['none', 'Nenhum secret local para este login'],
  ['unavailable', 'Não lido ou falha na leitura do secret local'],
  ['', 'Não lido ou falha na leitura do secret local'],
])('%s never presents an unverified local profile', async (state, label) => {
  vi.mocked(api.detail).mockResolvedValue(
    result({
      rows: [
        {
          ...rows[0],
          context: {
            association: 'associated',
            secret_state: state,
            profile: 'disabled-default-canary',
            upload_limit: '5000000',
            download_limit: '10000000',
          },
        },
      ],
      total: 1,
    }),
  );
  showPP();
  fireEvent.click(
    await screen.findByRole('button', { name: 'Detalhar duplicado row-1' }),
  );
  await waitForSessionReady();
  fireEvent.click(await screen.findByRole('tab', { name: 'Resumo' }));
  fireEvent.click(screen.getByText(/Mais informações/));
  expect(await screen.findByText(label)).toBeInTheDocument();
  expect(screen.queryByText('disabled-default-canary')).not.toBeInTheDocument();
  expect(screen.queryByText('Perfil do secret ativo')).not.toBeInTheDocument();
  expect(
    screen.getAllByText('Velocidade aplicada agora')[0],
  ).toBeInTheDocument();
  expect(
    screen
      .getAllByText('10 Mbps / 5 Mbps')
      .find((element) => element.closest('.kv')),
  ).toBeVisible();
  expect(
    screen.getAllByRole('button', { name: 'Ver evidência do secret' }),
  ).toHaveLength(1);
});
it('a concentrator without an observation has no obsolete manual top or page measurement', async () => {
  vi.mocked(api.current).mockResolvedValue(result({ total: 0 }));
  showPP();
  await screen.findByText(/Nenhuma leitura de sessões disponível/);
  expect(
    screen.queryByRole('button', { name: 'Top consumo' }),
  ).not.toBeInTheDocument();
  expect(readAPI.start).not.toHaveBeenCalled();
  expect(
    screen.queryByRole('button', { name: 'Medir banda da página' }),
  ).not.toBeInTheDocument();
  expect(
    screen.queryByRole('button', { name: 'Salvar referência desta leitura' }),
  ).not.toBeInTheDocument();
});
it('operational CSV uses the exact observation and returns focus after native cancellation', async () => {
  vi.mocked(api.exportOperational).mockResolvedValue('EXPORT_CANCELLED');
  render(
    <PPPoE
      profile="company"
      activation="active"
      device={device}
      back={vi.fn()}
    />,
  );
  const action = await screen.findByRole('button', {
    name: 'Exportar CSV operacional',
  });
  action.focus();
  fireEvent.click(action);
  const dialog = await screen.findByRole('dialog', { name: 'Exportar CSV?' });
  expect(
    within(dialog).getByText(
      'O arquivo contém dados identificáveis de assinantes: login, nome, IP e Caller ID.',
    ),
  ).toBeVisible();
  fireEvent.click(within(dialog).getByRole('button', { name: 'Exportar CSV' }));
  await waitFor(() =>
    expect(api.exportOperational).toHaveBeenCalledWith(
      'company',
      'active',
      device.id,
      obs.observation_id,
    ),
  );
  await waitFor(() => expect(action).toBeEnabled());
  expect(action).toHaveFocus();
  expect(
    screen.queryByText('Arquivo CSV operacional salvo.'),
  ).not.toBeInTheDocument();
  expect(api.export).not.toHaveBeenCalled();
});
it('FastTrack marks every displayed plan limit without a router action', async () => {
  vi.mocked(monitoringAPI.current).mockResolvedValue(
    result({
      total: 1,
      read: {
        scope: 'equipment',
        started_at: '',
        ended_at: '2026-10-28T17:00:00Z',
        duration_ns: 0,
        rows: [
          {
            kind: 'resource',
            uptime: { known: false, min: 0, max: 0 },
            health: {
              fasttrack_rules: 1,
              uptime: { known: false, min: 0, max: 0 },
              clock_offset: { known: false, min: 0, max: 0 },
            },
          },
        ],
      },
    }),
  );
  vi.mocked(api.detail).mockResolvedValue(
    result({
      total: 1,
      rows: [
        {
          ...rows[0],
          context: {
            association: 'associated',
            download_limit: '100000000',
            upload_limit: '50000000',
          },
        },
      ],
    }),
  );
  showPP();
  fireEvent.click(
    await screen.findByRole('button', { name: 'Detalhar duplicado row-1' }),
  );
  await waitForSessionReady();
  fireEvent.click(await screen.findByRole('tab', { name: 'Resumo' }));
  expect(
    (await screen.findAllByText('limite lido, não garantido')).find((element) =>
      element.closest('.kv'),
    ),
  ).toBeInTheDocument();
  expect(
    screen
      .getAllByText('100 Mbps / 50 Mbps')
      .find((element) => element.closest('.kv')),
  ).toHaveAttribute(
    'title',
    '100.000.000 bit/s download / 50.000.000 bit/s upload',
  );
  expect(
    screen.queryByRole('button', { name: /desativar FastTrack/i }),
  ).not.toBeInTheDocument();
});
it('VLAN peak uses raw counts, a configurable drop threshold and optional plan column', async () => {
  vi.mocked(api.groups).mockResolvedValue(
    result({
      total: 1,
      groups: [{ service: 'X-service', vlan: 100, count: 4, peak_7d: 10 }],
    }),
  );
  vi.mocked(api.list).mockResolvedValue(
    result({
      total: 1,
      rows: [
        {
          ...rows[0],
          context: {
            association: 'associated',
            download_limit: '100000000',
            upload_limit: '50000000',
          },
        },
      ],
    }),
  );
  vi.mocked(pppCatalogAPI.list).mockResolvedValue(
    result({
      entries: [
        {
          id: 'server',
          kind: 'server',
          name: 'X-service',
          service: 'X-service',
          device_id: 'device',
          concentrator: 'Fixture',
          interface: 'vlan100',
          vlan: 100,
          online: 4,
          registrations: 0,
          disabled: false,
          invalid: false,
          peak: 10,
          drop: 60,
        },
      ],
      options: {},
      catalog_dates: { device: new Date().toISOString() },
      total: 1,
    }),
  );
  showPP();
  fireEvent.click(screen.getByRole('tab', { name: 'Servidores PPPoE' }));
  const group = (
    await screen.findByRole('cell', { name: 'X-service' })
  ).closest('tr')!;
  expect(within(group).getByRole('cell', { name: '4' })).toBeVisible();
  expect(within(group).getByRole('cell', { name: '10' })).toBeVisible();
  expect(within(group).getByText('60%')).toHaveClass('st-off');
  fireEvent.change(screen.getByLabelText('Queda local'), {
    target: { value: '75' },
  });
  expect(within(group).getByText('60%')).not.toHaveClass('st-off');
  fireEvent.click(screen.getByRole('tab', { name: 'Sessões PPPoE' }));
  await screen.findByText('100 / 50 Mbps');
  expect(
    screen.queryByLabelText('Mostrar plano/limite'),
  ).not.toBeInTheDocument();
  expect(
    screen.getByRole('columnheader', { name: 'Plano' }),
  ).toBeInTheDocument();
  expect(screen.getByText('100 / 50 Mbps').closest('td')).toHaveAttribute(
    'title',
    '100.000.000 bit/s download / 50.000.000 bit/s upload',
  );
});
