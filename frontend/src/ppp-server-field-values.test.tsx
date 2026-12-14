import { fireEvent, render, screen, within } from '@testing-library/react';
import { expect, it, vi } from 'vitest';
import { PPPCatalogPanel } from './features/pppoe/ppp-catalog-panel';
import { pppCatalogAPI } from './platform/wails/presentation';

vi.mock('./platform/wails/presentation', async () =>
  (await import('./shared/testing/presentation-mock')).presentationMock(),
);

it('renders a reason on each unavailable PPPoE server field', async () => {
  vi.mocked(pppCatalogAPI.list).mockResolvedValue({
    code: 'OK',
    profile_id: 'p',
    activation_id: 'a',
    data: {
      total: 1,
      catalog_dates: { router: '2026-11-24T12:00:00Z' },
      entries: [
        {
          id: 'example',
          device_id: 'router',
          concentrator: 'Concentrador de teste',
          name: 'Serviço de teste',
          interface: 'ether9-teste',
          kind: 'server',
          online: 0,
          registrations: 0,
        },
      ],
    },
  });
  render(<PPPCatalogPanel profile="p" activation="a" screen="servers" />);
  const table = await screen.findByRole('table', { name: 'Servidores PPPoE' });
  fireEvent.click(screen.getByRole('button', { name: 'Colunas' }));
  fireEvent.click(screen.getByRole('checkbox', { name: 'Pico 7 dias' }));
  expect(
    within(table).getByTitle('Sem amostra nos últimos 7 dias'),
  ).toHaveTextContent('—');
  expect(
    within(table).getByTitle('Sem amostra para calcular a queda'),
  ).toHaveTextContent('—');
  expect(
    within(table).getByTitle('Não se aplica: interface sem VLAN'),
  ).toHaveTextContent('—');
});
