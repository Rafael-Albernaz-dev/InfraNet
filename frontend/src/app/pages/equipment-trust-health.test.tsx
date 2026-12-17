import { formatDate } from '../../features/equipment/network-format';
import { device, data } from '../../shared/testing/equipment-test-fixture';

import { beginAdd, openDeviceSheet } from '../test-navigation';
import {
  act,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from '@testing-library/react';
import { beforeEach, expect, it, vi } from 'vitest';
import { Equipment } from '../test-equipment-shell';

import { equipmentAPI as api } from '../../features/equipment/equipment-api';
import { pppoeReadAPI as readAPI } from '../../platform/wails/presentation';
import type { EquipmentResult } from '../../features/equipment/equipment-api';
vi.mock('../../platform/wails/presentation', async () =>
  (await import('../../shared/testing/presentation-mock')).presentationMock({
    deviceMonitoringAPI: {
      current: vi.fn().mockResolvedValue({
        code: 'OK',
        profile_id: 'company',
        activation_id: 'active',
        data: { total: 0 },
      }),
    },
  }),
);
beforeEach(resetEquipmentMocks);
import { resetEquipmentMocks } from '../../shared/testing/equipment-setup';
it('changed key stays visible without trust confirmation or authentication', async () => {
  const pinned = { ...device, fingerprint: 'SHA256:saved' };
  vi.mocked(api.list).mockResolvedValue(data([pinned]));
  vi.mocked(api.get).mockResolvedValue({
    ...data(),
    data: { ...data().data!, device: pinned },
  });
  vi.mocked(api.inspect).mockResolvedValue({
    ...data(),
    data: {
      ...data().data!,
      job: {
        id: 'changed',
        device_id: device.id,
        kind: 'trust.inspect',
        state: 'FAILED',
        code: 'TRUST_CHANGED',
      },
    },
  });
  render(<Equipment profile="X" activation="a" connected />);
  await openDeviceSheet('Router X');
  fireEvent.click(screen.getByRole('button', { name: 'Verificar identidade' }));
  expect(await screen.findByRole('alert')).toHaveTextContent(
    'A chave SSH mudou',
  );
  expect(
    screen.queryByRole('dialog', { name: 'Primeira conexão' }),
  ).not.toBeInTheDocument();
  expect(api.confirm).not.toHaveBeenCalled();
  expect(api.start).not.toHaveBeenCalled();
});
it.each(['OK', 'TRUST_CHANGED'])(
  'late inspection status %s cannot open a second dialog or place an error on a newer form',
  async (code) => {
    let resolve!: (r: EquipmentResult) => void;
    vi.mocked(api.inspect).mockResolvedValue({
      ...data(),
      data: {
        ...data().data!,
        job: {
          id: 'late-inspect-job',
          device_id: device.id,
          kind: 'trust.inspect',
          state: 'RUNNING',
          code: 'OK',
        },
      },
    });
    vi.mocked(api.status).mockImplementation(
      () =>
        new Promise((done) => {
          resolve = done;
        }),
    );
    render(
      <Equipment profile={'inspect-form-' + code} activation="a" connected />,
    );
    await openDeviceSheet('Router X');
    fireEvent.click(
      screen.getByRole('button', { name: 'Verificar identidade' }),
    );
    await waitFor(() => expect(api.status).toHaveBeenCalledTimes(1));
    await beginAdd();
    await screen.findByRole('heading', { name: 'Adicionar equipamento' });
    await act(async () =>
      resolve({
        ...data(),
        data: {
          ...data().data!,
          job: {
            id: 'late-inspect-job',
            device_id: device.id,
            kind: 'trust.inspect',
            state: code === 'OK' ? 'SUCCEEDED' : 'FAILED',
            code,
            fingerprint: code === 'OK' ? 'SHA256:fixture' : undefined,
          },
        },
      }),
    );
    expect(
      screen.queryByRole('dialog', { name: 'Primeira conexão' }),
    ).not.toBeInTheDocument();
    expect(
      screen.getByRole('heading', { name: 'Adicionar equipamento' }),
    ).toBeVisible();
    expect(screen.queryByText(/A chave SSH mudou/)).not.toBeInTheDocument();
    expect(api.confirm).not.toHaveBeenCalled();
    expect(api.start).not.toHaveBeenCalled();
  },
);
it('completed inspection polling updates the automatic pin without a confirmation modal', async () => {
  const job = {
    id: 'original-inspect-job',
    device_id: device.id,
    kind: 'trust.inspect',
    state: 'RUNNING',
    code: 'OK',
  };
  vi.mocked(api.inspect).mockResolvedValue({
    ...data(),
    data: { ...data().data!, job },
  });
  vi.mocked(api.status).mockResolvedValue({
    ...data(),
    data: {
      ...data().data!,
      job: { ...job, state: 'SUCCEEDED', fingerprint: 'SHA256:fixture' },
    },
  });
  render(<Equipment profile="inspect-original" activation="a" connected />);
  await openDeviceSheet('Router X');
  fireEvent.click(screen.getByRole('button', { name: 'Verificar identidade' }));
  await waitFor(() => expect(api.get).toHaveBeenCalled());
  expect(
    screen.queryByRole('dialog', { name: 'Primeira conexão' }),
  ).not.toBeInTheDocument();
  expect(api.start).not.toHaveBeenCalled();
  expect(api.confirm).not.toHaveBeenCalled();
});
it('renews physical ports automatically and shows optics only for the SFP port', async () => {
  const row = (kind: string, fields: Record<string, string>) => ({
    kind,
    uptime: { known: false, min: 0, max: 0 },
    concentrator: { fields },
  });
  vi.mocked(readAPI.start).mockResolvedValue({
    code: 'OK',
    profile_id: 'X',
    activation_id: 'a',
    data: {
      total: 0,
      job: { id: 'physical-job', state: 'RUNNING', code: 'OK' },
    },
  });
  vi.mocked(readAPI.status).mockResolvedValue({
    code: 'OK',
    profile_id: 'X',
    activation_id: 'a',
    data: {
      total: 3,
      job: { id: 'physical-job', state: 'SUCCEEDED', code: 'OK' },
      read: {
        scope: 'conc-physical',
        started_at: '2026-10-27T00:00:00Z',
        ended_at: '2026-10-27T00:00:02Z',
        duration_ns: 2e9,
        rows: [
          row('ethernet', { name: 'ether1', 'default-name': 'ether1' }),
          row('ethernet', { name: 'fibra', 'default-name': 'sfp-sfpplus1' }),
          row('sfp', {
            name: 'fibra',
            'sfp-module-present': 'yes',
            'sfp-rx-power': '-6dBm',
          }),
        ],
      },
    },
  });
  vi.mocked(api.list).mockResolvedValue(
    data([{ ...device, fingerprint: 'pinned' }]),
  );
  render(
    <Equipment profile="X" activation="a" connected targetID={device.id} />,
  );
  fireEvent.click(await screen.findByRole('tab', { name: 'Interfaces' }));
  fireEvent.click(screen.getByRole('tab', { name: 'Portas físicas' }));
  expect(await screen.findByRole('cell', { name: /RX -6dBm/ })).toBeVisible();
  expect(screen.getByRole('row', { name: /ether1/ })).not.toHaveTextContent(
    'dBm',
  );
  expect(readAPI.start).toHaveBeenCalledWith(
    'X',
    'a',
    device.id,
    expect.any(String),
    'conc-physical',
    '',
    [],
    device.revision,
  );
  expect(
    screen.queryByRole('button', { name: 'Medir banda da página' }),
  ).not.toBeInTheDocument();
});

it('equipment list projects saved health with role and explicit reading age', async () => {
  const at = new Date(Date.now() - 60000).toISOString();
  vi.mocked(api.list).mockResolvedValue(
    data([
      {
        ...device,
        monitoring_at: at,
        monitoring: {
          version: '7.14.3',
          cpu: 37,
          uptime: { known: true, min: 172800e9, max: 172801e9 },
          clock_offset: { known: false, min: 0, max: 0 },
        },
      },
    ]),
  );
  render(<Equipment profile="X" activation="a" connected />);
  const row = await screen.findByRole('row', { name: /Router X/ });
  expect(within(row).getByText('Concentrador')).toBeInTheDocument();
  fireEvent.click(screen.getByRole('button', { name: 'Colunas' }));
  const columns = within(screen.getByRole('menu', { name: 'Colunas' }));
  for (const name of ['CPU', 'Uptime', 'Última leitura']) {
    fireEvent.click(columns.getByRole('checkbox', { name }));
  }
  expect(within(row).getByText('37 %')).toBeInTheDocument();
  expect(within(row).getByText(/^2 d 0 h 1 min \d+ s$/)).toHaveAttribute(
    'title',
    '172.800–172.801 s (intervalo observado) · ' + formatDate(at),
  );
  expect(within(row).getByText('há 1 min')).toBeInTheDocument();
});
