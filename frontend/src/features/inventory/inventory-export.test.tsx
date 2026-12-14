import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { expect, it, vi } from 'vitest';
import { inventoryExportAPI } from '../../platform/wails/inventory';
import { InventoryExportButton } from './inventory-export';

vi.mock('../../platform/wails/inventory', () => ({
  inventoryExportAPI: { save: vi.fn(async () => 'OK') },
}));

it('exports the rows and column order of the visible table without the credential column', async () => {
  render(
    <section>
      <InventoryExportButton
        profile="company"
        activation="active"
        disabled={false}
      />
      <div className="inventory-standard">
        <table>
          <thead>
            <tr>
              <th data-column="status">Estado</th>
              <th data-column="credential">Credencial</th>
              <th data-column="equipment">Equipamento</th>
            </tr>
          </thead>
          <tbody>
            <tr data-device-id="one">
              <td>ONLINE</td>
              <td>Não exportar</td>
              <td>Equipamento Um</td>
            </tr>
            <tr hidden data-device-id="two">
              <td>OFFLINE</td>
              <td>Não exportar</td>
              <td>Equipamento Oculto</td>
            </tr>
          </tbody>
        </table>
      </div>
    </section>,
  );
  fireEvent.click(screen.getByRole('button', { name: 'Exportar inventário' }));
  await waitFor(() =>
    expect(inventoryExportAPI.save).toHaveBeenCalledWith(
      'company',
      'active',
      ['status', 'equipment'],
      [['ONLINE', 'Equipamento Um']],
    ),
  );
});
