import { render, screen, waitFor } from '@testing-library/react';
import { beforeEach, expect, it, vi } from 'vitest';
import {
  pppCatalogAPI,
  type PPPEntry,
} from '../../platform/wails/presentation';
import type { Device } from './equipment-api';
import { EquipmentLinkedCard } from './equipment-linked-card';
import { RadioRoles } from './radio-contract';

vi.mock('../../platform/wails/presentation', async () =>
  (await import('../../shared/testing/presentation-mock')).presentationMock({}),
);

const concentrator: Device = {
  id: 'conc-1',
  name: 'CCR-CENTRO',
  role: 'concentrator',
  revision: 1,
} as Device;

const apOne: Device = {
  id: 'ap-1',
  name: 'AP-NORTE',
  role: RadioRoles.ap,
  revision: 1,
  pulse: { state: 'ONLINE' },
} as Device;

const apTwo: Device = {
  id: 'ap-2',
  name: 'AP-SUL',
  role: RadioRoles.ap,
  revision: 1,
  pulse: { state: 'ONLINE' },
} as Device;

function sessionEntry(idx: number): PPPEntry {
  return {
    id: `sess-${idx}`,
    kind: 'session',
    name: `cliente-${idx}`,
    device_id: 'conc-1',
    concentrator: 'CCR-CENTRO',
    online: 1,
    registrations: 0,
    session: {
      login: `cliente-${idx}`,
      linked_device_name: `CPE-${idx}`,
    } as PPPEntry['session'],
  };
}

beforeEach(() => {
  vi.clearAllMocks();
});

it('paginates sessions past 200 to count all linked CPEs', async () => {
  const page1 = Array.from({ length: 200 }, (_, i) => sessionEntry(i + 1));
  const page2 = Array.from({ length: 5 }, (_, i) => sessionEntry(i + 201));
  vi.mocked(pppCatalogAPI.list).mockImplementation(
    async (_p, _a, _d, query, cursor) => {
      if (query.screen === 'servers') {
        return {
          code: 'OK',
          profile_id: 'p',
          activation_id: 'a',
          data: { total: 0, entries: [] },
        };
      }
      if (cursor === '') {
        return {
          code: 'OK',
          profile_id: 'p',
          activation_id: 'a',
          data: { total: 205, entries: page1, next_cursor: 'cursor-2' },
        };
      }
      return {
        code: 'OK',
        profile_id: 'p',
        activation_id: 'a',
        data: { total: 205, entries: page2, next_cursor: '' },
      };
    },
  );

  render(
    <EquipmentLinkedCard
      profile="p"
      activation="a"
      device={concentrator}
      devices={[concentrator]}
      openEquipment={vi.fn()}
      onViewCPEs={vi.fn()}
    />,
  );

  await waitFor(() =>
    expect(screen.getByText(/205 vinculadas/)).toBeInTheDocument(),
  );
  expect(pppCatalogAPI.list).toHaveBeenCalledTimes(3);
});

it('does not claim "Nenhuma CPE vinculada" while loading or on error', async () => {
  let resolveServers!: (
    v: Awaited<ReturnType<typeof pppCatalogAPI.list>>,
  ) => void;
  vi.mocked(pppCatalogAPI.list).mockImplementation((_p, _a, _d, query) => {
    if (query.screen === 'servers') {
      return new Promise((resolve) => {
        resolveServers = resolve;
      });
    }
    return Promise.resolve({
      code: 'UNAVAILABLE',
      profile_id: 'p',
      activation_id: 'a',
      data: { total: 0, entries: [] },
    });
  });

  const { rerender } = render(
    <EquipmentLinkedCard
      profile="p"
      activation="a"
      device={concentrator}
      devices={[concentrator]}
      openEquipment={vi.fn()}
      onViewCPEs={vi.fn()}
    />,
  );

  expect(
    screen.getByRole('status', { name: 'Carregando' }),
  ).toBeInTheDocument();
  expect(screen.queryByTitle('Nenhuma CPE vinculada')).not.toBeInTheDocument();

  resolveServers({
    code: 'OK',
    profile_id: 'p',
    activation_id: 'a',
    data: { total: 0, entries: [] },
  });

  await waitFor(() =>
    expect(
      screen.getByText('Não foi possível carregar os equipamentos ligados'),
    ).toBeInTheDocument(),
  );
  expect(screen.queryByTitle('Nenhuma CPE vinculada')).not.toBeInTheDocument();

  vi.mocked(pppCatalogAPI.list).mockResolvedValue({
    code: 'OK',
    profile_id: 'p',
    activation_id: 'a',
    data: { total: 0, entries: [] },
  });
  rerender(
    <EquipmentLinkedCard
      profile="p"
      activation="a"
      device={{ ...concentrator, revision: 2 }}
      devices={[concentrator]}
      openEquipment={vi.fn()}
      onViewCPEs={vi.fn()}
    />,
  );
  await waitFor(() =>
    expect(screen.getByTitle('Nenhuma CPE vinculada')).toBeInTheDocument(),
  );
});

it('does not re-query ppp.list when only the devices inventory prop changes', async () => {
  vi.mocked(pppCatalogAPI.list).mockImplementation(async (_p, _a, _d, q) => ({
    code: 'OK',
    profile_id: 'p',
    activation_id: 'a',
    data: {
      total: q.screen === 'servers' ? 1 : 0,
      entries:
        q.screen === 'servers'
          ? [
              {
                id: 'srv-1',
                kind: 'server',
                name: 'pppoe-1',
                device_id: 'conc-1',
                concentrator: 'CCR-CENTRO',
                online: 0,
                registrations: 0,
                aps: ['AP-NORTE', 'AP-SUL'],
              },
            ]
          : [],
    },
  }));

  const { rerender } = render(
    <EquipmentLinkedCard
      profile="p"
      activation="a"
      device={concentrator}
      devices={[concentrator, apOne]}
      openEquipment={vi.fn()}
      onViewCPEs={vi.fn()}
    />,
  );

  await waitFor(() =>
    expect(
      screen.getByRole('button', { name: /AP-NORTE/ }),
    ).toBeInTheDocument(),
  );
  expect(pppCatalogAPI.list).toHaveBeenCalledTimes(2);

  rerender(
    <EquipmentLinkedCard
      profile="p"
      activation="a"
      device={concentrator}
      devices={[concentrator, apOne, apTwo]}
      openEquipment={vi.fn()}
      onViewCPEs={vi.fn()}
    />,
  );

  expect(screen.getByRole('button', { name: /AP-SUL/ })).toBeInTheDocument();
  expect(pppCatalogAPI.list).toHaveBeenCalledTimes(2);
});
