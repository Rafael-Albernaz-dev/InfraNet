import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import {
  eventsAPI,
  type EventRow,
  type EventsResult,
} from '../../platform/wails/presentation';
import type { TablePreference } from '../../shared/ui/table-model';
import { TablePreferences } from '../../shared/ui/table-preferences';
import { EventsView } from './events-view';

vi.mock('../../platform/wails/presentation', async () =>
  (await import('../../shared/testing/presentation-mock')).presentationMock(),
);

function okEvents(rows: EventRow[]): EventsResult {
  return {
    code: 'OK',
    profile_id: 'company-1',
    activation_id: 'act-1',
    data: {
      rows,
      total: rows.length,
      at: new Date().toISOString(),
      devices: [
        { id: 'dev-ccr', name: 'CCR-CENTRO' },
        { id: 'dev-ap', name: 'AP-NORTE' },
      ],
    },
  };
}

describe('EventsView · filtro inicial de navegação', () => {
  it('filtro de chegada por initialDeviceId não persiste na preferência e some ao limpar', async () => {
    vi.mocked(eventsAPI.list).mockResolvedValue(
      okEvents([
        {
          device_id: 'dev-ap',
          device: 'AP-NORTE',
          kind: 'READ_FAILING',
          subject: '',
          started_at: '2026-12-01T10:00:00Z',
          ended_at: '',
          before: '12h',
          after: 'timeout',
          reason: '',
          source: 'collector',
        },
      ]),
    );
    let stored: TablePreference | undefined;
    const port = {
      scope: 'company-1|act-1',
      load: vi.fn(async () => stored),
      save: vi.fn(async (_id: string, pref: TablePreference) => {
        stored = pref;
      }),
    };

    const first = render(
      <TablePreferences.Provider value={port}>
        <EventsView
          profile="company-1"
          activation="act-1"
          connected
          openEquipment={vi.fn()}
          initialDeviceId="dev-ap"
        />
      </TablePreferences.Provider>,
    );

    await waitFor(() =>
      expect(eventsAPI.list).toHaveBeenCalledWith(
        'company-1',
        'act-1',
        expect.objectContaining({ device_id: 'dev-ap' }),
      ),
    );
    expect(port.save).not.toHaveBeenCalled();

    const deviceSelect = await screen.findByLabelText('Equipamento');
    expect(deviceSelect).toHaveValue('dev-ap');
    fireEvent.change(deviceSelect, { target: { value: '' } });
    await waitFor(() =>
      expect(eventsAPI.list).toHaveBeenLastCalledWith(
        'company-1',
        'act-1',
        expect.not.objectContaining({ device_id: 'dev-ap' }),
      ),
    );
    first.unmount();

    vi.mocked(eventsAPI.list).mockClear();
    render(
      <TablePreferences.Provider value={port}>
        <EventsView
          profile="company-1"
          activation="act-1"
          connected
          openEquipment={vi.fn()}
        />
      </TablePreferences.Provider>,
    );
    await waitFor(() =>
      expect(eventsAPI.list).toHaveBeenCalledWith(
        'company-1',
        'act-1',
        expect.not.objectContaining({ device_id: expect.anything() }),
      ),
    );
  });
});
