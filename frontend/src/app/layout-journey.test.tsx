import { findDevicePrimary } from './test-navigation';
import { waitForSessionReady } from '../shared/testing/session-ready';
import {
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from '@testing-library/react';
import { afterEach, expect, it, vi } from 'vitest';
import App from './App';
import type {
  Device,
  DeviceInput,
  CredentialInput,
  Result,
} from '../platform/wails/presentation';
import { RadioTransports } from '../features/equipment/radio-contract';

function fixtureDaemon() {
  let snapshot: Result = {
    code: 'OK',
    request_id: 'synthetic',
    instance_id: 'synthetic',
    activation_id: 'a',
    profile_id: '',
    heartbeat: 1,
    authenticated: false,
    setup: false,
    name: '',
    theme: 'light',
    recovery: '',
    companies: [],
  };
  const devices: Device[] = [];
  const credentials = [
    {
      id: 'credential',
      alias: 'Leitura sintética',
      user: 'reader',
      revision: 1,
      links: 0,
    },
  ];
  const eq = (data = {}) => ({
    code: 'OK',
    profile_id: 'company',
    activation_id: 'a',
    data: {
      devices,
      credentials,
      total_devices: devices.length,
      vault_available: true,
      next_cursor: 0,
      ...data,
    },
  });
  const pp = (data = {}) => ({
    code: 'OK',
    profile_id: 'company',
    activation_id: 'a',
    data: { total: 0, ...data },
  });
  const row = {
    row_id: 'row',
    remote_id: '*1',
    session_id: 'session',
    login: 'cliente-sintetico',
    address: '192.0.2.101',
    caller_id: '02:00:5e:00:00:01',
    uptime: { min: 1e9, max: 1e9, known: true },
    state: 'ONLINE',
    duplicates: 1,
  };
  const current = {
    observation_id: 'observation',
    count: 1,
    online: 1,
    offline: 0,
    quality: { status: 'complete' },
    provenance: { ended_at: '2026-11-04T12:00:00Z' },
  };
  const reading = (scope: string) => ({
    scope,
    started_at: '2026-11-04T12:00:00Z',
    ended_at: '2026-11-04T12:00:02Z',
    duration_ns: 2e9,
    rows:
      scope === 'traffic'
        ? [
            {
              ...row,
              kind: 'traffic',
              traffic: {
                points: [
                  { t: 0, d: 1e6, u: 1e5 },
                  { t: 2000, d: 2e6, u: 2e5 },
                ],
                download_bytes: '10',
                upload_bytes: '2',
                covered_ns: 2e9,
                gaps: 0,
              },
            },
          ]
        : [],
  });
  const bindings = {
    Status: vi.fn(async () => snapshot),
    Login: vi.fn(async () => {
      snapshot = {
        ...snapshot,
        authenticated: true,
        setup: false,
        name: 'Operador',
        companies: [{ id: 'company', name: 'Empresa sintética' }],
      };
      return snapshot;
    }),
    SelectCompany: vi.fn(async () => {
      snapshot = { ...snapshot, profile_id: 'company' };
      return snapshot;
    }),
    GetBrand: vi.fn(async () => ({
      ...snapshot,
      brand: { name: '', logo: '', accent: 'teal' },
    })),
    ListEquipmentFiltered: vi.fn(async () => eq()),
    ListCredentials: vi.fn(async () => eq()),
    GetEquipment: vi.fn(async () => eq({ device: devices[0] })),
    SaveEquipment: vi.fn(async (_p: string, _a: string, input: DeviceInput) => {
      devices.push({
        ...input,
        name: 'Concentrador sintético',
        identity: 'Concentrador sintético',
        transport: RadioTransports.ssh,
        active: true,
        revision: 1,
        fingerprint: 'SHA256:synthetic',
        trust_origin: 'automatic-tofu',
      } as Device);
      return eq({ device: devices[0] });
    }),
    InspectTrust: vi.fn(async () =>
      eq({
        job: {
          id: 'trust',
          device_id: devices[0].id,
          kind: 'trust.inspect',
          state: 'SUCCEEDED',
          code: 'OK',
          fingerprint: 'SHA256:synthetic',
        },
      }),
    ),
    ConfirmTrust: vi.fn(async () => eq()),
    StartQuery: vi.fn(async () =>
      eq({
        job: {
          id: 'query',
          device_id: devices[0].id,
          kind: 'device.query-start',
          state: 'SUCCEEDED',
          code: 'OK',
        },
      }),
    ),
    PutCredential: vi.fn(
      async (_p: string, _a: string, input: CredentialInput) => {
        credentials.push({
          id: input.id,
          alias: input.alias,
          user: input.user,
          revision: 1,
          links: 0,
        });
        return eq();
      },
    ),
    ListPPP: vi.fn(async () => pp({ entries: [], catalog_dates: {} })),
    GetPPPoECurrent: vi.fn(async () => pp({ current })),
    ListPPPoEReferences: vi.fn(async () => pp({ references: [] })),
    ListPPPoESessions: vi.fn(async () => pp({ rows: [row], total: 1 })),
    GetPPPoESession: vi.fn(async () => pp({ rows: [row], total: 1 })),
    PPPoEContextCounts: vi.fn(async () => pp({ groups: [] })),
    GetDeviceMonitoring: vi.fn(async () => pp({ read: reading('equipment') })),
    GetPPPoEDiagnostic: vi.fn(async () => pp()),
    GetRadioLink: vi.fn(async () => pp()),
    GetRadioIndexPage: vi.fn(async () => pp()),
    StartPPPoERead: vi.fn(
      async (_p: string, _a: string, _d: string, _op: string, scope: string) =>
        pp({ job: { id: scope, state: 'RUNNING', code: 'OK' } }),
    ),
    PPPoEReadStatus: vi.fn(async (_p: string, _a: string, scope: string) =>
      pp({
        job: {
          id: scope,
          state: scope === 'traffic' ? 'RUNNING' : 'SUCCEEDED',
          code: 'OK',
        },
        read: reading(scope),
      }),
    ),
    StopPPPoETraffic: vi.fn(async () =>
      pp({
        job: { id: 'traffic', state: 'CANCELLED', code: 'CANCELLED' },
        read: reading('traffic'),
      }),
    ),
    CancelPPPoEReadOperation: vi.fn(async () => pp()),
    CancelPPPoERead: vi.fn(async () => pp()),
  };
  return { bindings, devices };
}
afterEach(() => {
  vi.stubGlobal('go', undefined);
  localStorage.clear();
});

it('reads only the visible PPP table in the authenticated app', async () => {
  const { bindings, devices } = fixtureDaemon();
  devices.push({
    id: 'fixture-ccr',
    name: 'Concentrador sintético',
    role: 'concentrator',
    address: '192.0.2.1',
    port: 22,
    revision: 1,
    transport: RadioTransports.ssh,
    active: true,
  } as Device);
  vi.stubGlobal('go', { presentation: { App: bindings } });
  render(<App />);
  await waitFor(() =>
    expect(screen.getByRole('button', { name: 'Entrar' })).toBeEnabled(),
  );
  fireEvent.change(screen.getByLabelText('Usuário'), {
    target: { value: 'operador' },
  });
  fireEvent.change(screen.getByLabelText('Senha', { exact: true }), {
    target: { value: 'senha exclusivamente sintética' },
  });
  fireEvent.click(screen.getByRole('button', { name: 'Entrar' }));
  fireEvent.doubleClick(
    await screen.findByRole('cell', { name: 'Empresa sintética' }),
  );
  const nav = await screen.findByRole('navigation', { name: 'Menu' });
  fireEvent.click(within(nav).getByRole('link', { name: 'PPP' }));
  await screen.findByRole('table', { name: 'Sessões PPPoE' });
  expect(bindings.ListPPP).toHaveBeenCalledExactlyOnceWith(
    'company',
    'a',
    '',
    expect.objectContaining({ screen: 'sessions' }),
    '',
  );
  fireEvent.click(await screen.findByRole('link', { name: 'Planos' }));
  await screen.findByRole('table', { name: 'Planos' });
  expect(bindings.ListPPP).toHaveBeenCalledTimes(2);
  expect(bindings.ListPPP).toHaveBeenLastCalledWith(
    'company',
    'a',
    '',
    expect.objectContaining({ screen: 'profiles' }),
    '',
  );

  fireEvent.click(
    within(screen.getByRole('navigation', { name: 'Menu' })).getByRole('link', {
      name: 'Visão geral',
    }),
  );
  fireEvent.click(
    await screen.findByRole('button', { name: /Clientes PPPoE/ }),
  );
  await screen.findByText('Filtro da Visão geral · Sessões PPPoE online');
  await waitFor(() =>
    expect(bindings.ListPPP).toHaveBeenLastCalledWith(
      'company',
      'a',
      '',
      expect.objectContaining({
        screen: 'sessions',
        filters: { state: 'ONLINE' },
      }),
      '',
    ),
  );
  fireEvent.click(screen.getByRole('button', { name: 'Limpar filtro' }));
  await waitFor(() =>
    expect(bindings.ListPPP).toHaveBeenLastCalledWith(
      'company',
      'a',
      '',
      expect.objectContaining({ screen: 'sessions', filters: {} }),
      '',
    ),
  );
});

it('mantém o percurso de conta, empresa, cadastro, credencial, ficha e sessão ligado aos bindings existentes', async () => {
  const { bindings, devices } = fixtureDaemon();
  vi.stubGlobal('go', { presentation: { App: bindings } });
  const { baseElement } = render(<App />);
  await waitFor(() =>
    expect(screen.getByRole('button', { name: 'Entrar' })).toBeEnabled(),
  );
  fireEvent.change(screen.getByLabelText('Usuário'), {
    target: { value: 'operador' },
  });
  fireEvent.change(screen.getByLabelText('Senha', { exact: true }), {
    target: { value: 'senha exclusivamente sintética' },
  });
  fireEvent.click(screen.getByRole('button', { name: 'Entrar' }));
  fireEvent.doubleClick(
    await screen.findByRole('cell', { name: 'Empresa sintética' }),
  );
  fireEvent.click(await screen.findByRole('link', { name: 'Equipamentos' }));
  fireEvent.click(
    await screen.findByRole('button', { name: 'Adicionar equipamento' }),
  );
  await screen.findByRole('heading', { name: 'Adicionar equipamento' });
  const form = within(screen.getByRole('main'));
  expect(form.queryByLabelText('Nome')).not.toBeInTheDocument();
  fireEvent.change(form.getByLabelText('IP de gerenciamento'), {
    target: { value: '192.0.2.1' },
  });
  fireEvent.change(form.getByLabelText('Papel do equipamento'), {
    target: { value: 'concentrator' },
  });
  if (form.queryByRole('button', { name: 'Usar credencial existente' }))
    fireEvent.click(
      form.getByRole('button', { name: 'Usar credencial existente' }),
    );
  fireEvent.change(form.getByLabelText('Credencial de consulta'), {
    target: { value: 'credential' },
  });
  fireEvent.click(form.getByRole('button', { name: /^Salvar$/ }));
  fireEvent.click(await screen.findByRole('button', { name: 'Ver na lista' }));
  fireEvent.doubleClick(
    await screen.findByRole('cell', { name: 'Concentrador sintético' }),
  );
  expect(bindings.InspectTrust).not.toHaveBeenCalled();
  fireEvent.click(
    await findDevicePrimary(baseElement, 'Concentrador sintético'),
  );
  expect(bindings.ConfirmTrust).not.toHaveBeenCalled();
  await waitFor(() => expect(bindings.StartQuery).toHaveBeenCalledOnce());
  expect(bindings.Login).toHaveBeenCalledWith(
    'operador',
    'senha exclusivamente sintética',
    true,
  );
  expect(bindings.SelectCompany).toHaveBeenCalledWith('company');
  expect(bindings.SaveEquipment).toHaveBeenCalledOnce();
  expect(bindings.ConfirmTrust).not.toHaveBeenCalled();
  fireEvent.click(screen.getByRole('link', { name: 'Credenciais' }));
  fireEvent.click(
    await screen.findByRole('button', { name: 'Adicionar credencial' }),
  );
  const credential = within(
    await screen.findByRole('dialog', { name: 'Credenciais de consulta' }),
  );
  fireEvent.change(credential.getByLabelText('Alias'), {
    target: { value: 'Nova leitura' },
  });
  fireEvent.change(credential.getByLabelText('Usuário remoto'), {
    target: { value: 'novo-reader' },
  });
  fireEvent.change(credential.getByLabelText('Senha remota'), {
    target: { value: 'credencial exclusivamente sintética' },
  });
  fireEvent.click(
    credential.getByRole('button', { name: 'Salvar credencial' }),
  );
  await waitFor(() => expect(bindings.PutCredential).toHaveBeenCalledOnce());
  fireEvent.click(screen.getByRole('link', { name: 'Lista' }));
  fireEvent.doubleClick(
    await screen.findByRole('cell', { name: 'Concentrador sintético' }),
  );
  const sheetTabs = within(
    await waitFor(() => {
      const list = screen
        .getAllByRole('tablist')
        .find((el) => el.getAttribute('aria-label') !== 'Abas abertas');
      if (!list) throw new Error('sheet tablist not ready');
      return list;
    }),
  );
  for (const tab of [
    'Resumo',
    'Interfaces',
    'IP',
    'Firewall',
    'Sistema',
    'Monitoramento',
    'Acesso',
    'PPP',
  ]) {
    fireEvent.click(sheetTabs.getByRole('tab', { name: tab }));
    expect(sheetTabs.getByRole('tab', { name: tab })).toHaveAttribute(
      'aria-selected',
      'true',
    );
  }
  fireEvent.click(
    await screen.findByRole('button', {
      name: 'Detalhar cliente-sintetico *1',
    }),
  );
  const initialSession = within(await waitForSessionReady());
  fireEvent.click(initialSession.getByRole('tab', { name: 'Tráfego' }));
  await waitFor(() =>
    expect(bindings.StartPPPoERead).toHaveBeenCalledWith(
      'company',
      'a',
      devices[0].id,
      expect.any(String),
      'traffic',
      'observation',
      ['row'],
      1,
    ),
  );
  const session = within(
    screen.getByRole('region', { name: 'Detalhes da sessão' }),
  );
  expect(session.queryByText('Ainda sem leitura')).toBeNull();
  expect(session.queryByRole('button', { name: 'Ver ao vivo' })).toBeNull();
  expect(session.queryByRole('button', { name: 'Parar' })).toBeNull();
  fireEvent.click(await session.findByRole('button', { name: 'Pausar' }));
  expect(session.getByRole('button', { name: 'Retomar' })).toBeVisible();
  expect(bindings.StopPPPoETraffic).not.toHaveBeenCalled();
  fireEvent.click(session.getByRole('tab', { name: 'Resumo' }));
  await waitFor(() =>
    expect(bindings.CancelPPPoERead).toHaveBeenCalledWith(
      'company',
      'a',
      'traffic',
    ),
  );
  fireEvent.click(screen.getByRole('tab', { name: 'Tráfego' }));
  await waitFor(() =>
    expect(
      bindings.StartPPPoERead.mock.calls.filter(
        (call) => call[4] === 'traffic',
      ),
    ).toHaveLength(2),
  );
  fireEvent.click(await screen.findByRole('button', { name: 'Ver tabela' }));
  expect(screen.getByRole('columnheader', { name: 'Horário' })).toBeVisible();
  fireEvent.click(screen.getByRole('tab', { name: 'Resumo' }));
  await waitFor(() =>
    expect(
      bindings.CancelPPPoERead.mock.calls.filter(
        (call) => call.at(-1) === 'traffic',
      ),
    ).toHaveLength(2),
  );
  expect(
    session.queryByRole('button', { name: 'Medir banda' }),
  ).not.toBeInTheDocument();
  expect(
    session.queryByRole('button', { name: 'Top consumo' }),
  ).not.toBeInTheDocument();
  fireEvent.click(screen.getByRole('button', { name: 'Voltar' }));
  fireEvent.click(screen.getByRole('link', { name: 'Lista' }));
  expect(
    await screen.findByRole('heading', { name: 'Equipamentos' }),
  ).toBeVisible();
});
