import { render, screen, waitFor, within } from '@testing-library/react';
import { expect, it, vi } from 'vitest';
import { radioAPI } from '../../platform/wails/presentation';
import {
  device,
  reading,
  response,
} from '../../shared/testing/radio-test-fixtures';
import { RadioEquipment } from './radio-equipment-panel';
import { TablePreferences } from '../../shared/ui/table-preferences';
import type { TablePreference } from '../../shared/ui/table-model';

vi.mock('../../platform/wails/presentation', async () =>
  (await import('../../shared/testing/presentation-mock')).presentationMock(),
);

it('shows the linked CPE model beside its link in AP Clients', async () => {
  vi.mocked(radioAPI.current).mockResolvedValue(
    response({
      reading: {
        ...reading,
        clients: [
          {
            ...reading.clients[0],
            cpe_id: 'linked-device',
            cpe_model: 'WOM 5A MiMo',
          },
          {
            ...reading.clients[0],
            mac: '02:00:00:00:10:22',
            name: 'Estação sem vínculo',
          },
        ],
      },
    }),
  );
  render(
    <TablePreferences.Provider
      value={{ scope: 'test', load: loadPreviousAPColumns, save: vi.fn() }}
    >
      <RadioEquipment
        profile="company"
        activation="active"
        device={device}
        tab="Clientes"
        blocked={false}
        openEquipment={() => {}}
      />
    </TablePreferences.Provider>,
  );
  const table = await screen.findByRole('table');
  expect(
    await within(table).findByRole('columnheader', { name: /Modelo da CPE/ }),
  ).toBeVisible();
  const linked = within(table).getByRole('row', { name: /WOM 5A MiMo/ });
  expect(
    within(linked).getByRole('link', { name: 'linked-device' }),
  ).toBeVisible();
  expect(within(table).getByTitle('Sem CPE vinculada')).toHaveTextContent('—');
  await waitFor(() =>
    expect(
      within(table).queryByRole('columnheader', { name: /^CCQ/ }),
    ).toBeNull(),
  );
});

async function loadPreviousAPColumns(
  id: string,
): Promise<TablePreference | undefined> {
  if (id !== 'radio-tables') return undefined;
  return {
    columns: ['column-1', 'cpe-model', 'column-2'],
    manual: [],
    filters: {},
    search: '',
    sort: null,
    page_size: 50,
  };
}
