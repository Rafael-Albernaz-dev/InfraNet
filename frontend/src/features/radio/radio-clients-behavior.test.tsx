import { fireEvent, render, screen, within } from '@testing-library/react';
import { expect, it, vi } from 'vitest';
import { radioAPI } from '../../platform/wails/presentation';
import {
  device,
  reading,
  response,
} from '../../shared/testing/radio-test-fixtures';
import { SessionRoute } from '../equipment/session-navigation';
import { RadioEquipment } from './radio-equipment-panel';

vi.mock('../../platform/wails/presentation', async () =>
  (await import('../../shared/testing/presentation-mock')).presentationMock(),
);

it('selects on single click and opens PPPoE session on double click for a client with login', async () => {
  const openSession = vi.fn();
  const openEquipment = vi.fn();
  vi.mocked(radioAPI.current).mockResolvedValue(
    response({
      reading: {
        ...reading,
        clients: [
          {
            ...reading.clients[0],
            login: 'cliente-0001',
            cpe_id: 'CPE-0001',
            session: {
              concentrator_id: 'CCR-CENTRO',
              observation_id: 'obs-1',
              row_id: 'row-1',
              client: 'Cliente 0001',
              address: '198.51.100.10',
            },
          },
        ],
      },
    }),
  );
  render(
    <SessionRoute.Provider
      value={{
        active: false,
        open: openSession,
        back: vi.fn(),
        leave: vi.fn(),
      }}
    >
      <RadioEquipment
        profile="company"
        activation="active"
        device={device}
        tab="Clientes"
        blocked={false}
        openEquipment={openEquipment}
      />
    </SessionRoute.Provider>,
  );
  const table = await screen.findByRole('table');
  const row = within(table).getByRole('row', { name: /cliente-0001/ });
  fireEvent.click(row);
  expect(row).toHaveAttribute('data-selected', 'true');
  expect(openSession).not.toHaveBeenCalled();

  fireEvent.doubleClick(row);
  expect(openSession).toHaveBeenCalledWith({
    device: 'CCR-CENTRO',
    observation: 'obs-1',
    row: 'row-1',
    login: 'cliente-0001',
  });
});

it('opens Client in AP on double click when client has no login and renders FieldValue for missing IP', async () => {
  vi.mocked(radioAPI.current).mockResolvedValue(
    response({
      reading: {
        ...reading,
        clients: [
          {
            ...reading.clients[0],
            login: '',
            last_ip: '',
            mac: '02:00:5E:00:00:A9',
            name: 'Estação bridge',
          },
        ],
      },
    }),
  );
  render(
    <RadioEquipment
      profile="company"
      activation="active"
      device={device}
      tab="Clientes"
      blocked={false}
      openEquipment={vi.fn()}
    />,
  );
  const table = await screen.findByRole('table');
  expect(
    within(table).getByTitle('Sem sessão PPPoE com este MAC'),
  ).toHaveTextContent('—');
  const row = within(table).getByRole('row', { name: /Login não achado/ });
  fireEvent.doubleClick(row);
  expect(await screen.findByText('Visto pelo AP')).toBeVisible();
});

it('shows Criando a CPE stage in place and transitions to CPE link without leaving the tab', async () => {
  vi.mocked(radioAPI.current).mockResolvedValue(
    response({
      reading: {
        ...reading,
        clients: [
          {
            ...reading.clients[0],
            login: 'cliente-0015',
            creating: true,
            creating_stage: 2,
          },
        ],
      },
    }),
  );
  render(
    <RadioEquipment
      profile="company"
      activation="active"
      device={device}
      tab="Clientes"
      blocked={false}
      openEquipment={vi.fn()}
    />,
  );
  expect(await screen.findByText('Criando a CPE…')).toBeVisible();
  expect(screen.getByText(/pelo MAC, etapa 2 de 4/)).toBeVisible();
  expect(screen.queryByText('Detalhes da leitura')).not.toBeInTheDocument();

  vi.mocked(radioAPI.current).mockResolvedValue(
    response({
      reading: {
        ...reading,
        clients: [
          {
            ...reading.clients[0],
            login: 'cliente-0015',
            creating: false,
            cpe_id: 'CPE-0015',
          },
        ],
      },
    }),
  );
  const reopen = screen.getByRole('button', {
    name: 'Reabrir rádio armazenado',
  });
  fireEvent.click(reopen);
  expect(await screen.findByRole('link', { name: 'CPE-0015' })).toBeVisible();
});

it('shows unbuilt L-CONC-B2 blocks for AP IP, Sistema and Monitoramento tabs', async () => {
  vi.mocked(radioAPI.current).mockResolvedValue(response({ reading }));
  for (const tab of ['IP', 'Sistema', 'Monitoramento']) {
    const { unmount } = render(
      <RadioEquipment
        profile="company"
        activation="active"
        device={device}
        tab={tab}
        blocked={false}
        openEquipment={vi.fn()}
      />,
    );
    expect(
      await screen.findByText(/Ainda não existe \(L-CONC-B2\)/),
    ).toBeVisible();
    unmount();
  }
});
