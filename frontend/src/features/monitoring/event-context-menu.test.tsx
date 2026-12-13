import { fireEvent, render, screen, within } from '@testing-library/react';
import { expect, it, vi } from 'vitest';
import type { EventRow } from '../../platform/wails/events';
import { DeviceConsoleContext } from '../../shared/device-console-context';
import { DataTable } from '../../shared/ui/DataTable';
import { eventRoute } from '../../shared/event-navigation';
import {
  WorkspaceContext,
  type WorkspaceActions,
} from '../../shared/workspace-context';
import { eventDestination, eventRowActions } from './event-actions';
import { EventContextMenu } from './event-context-menu';

function fixture(overrides: Partial<EventRow> = {}): EventRow {
  return {
    event_id: 'fixture',
    device: 'Roteador',
    device_id: 'router-fixture',
    kind: 'PORT_DOWN',
    subject: 'ether7',
    started_at: new Date().toISOString(),
    ended_at: '',
    before: '',
    after: '',
    reason: '',
    source: 'router_log',
    log_available: true,
    ...overrides,
  };
}

function workspace(): WorkspaceActions {
  return {
    isSecondaryWindow: false,
    openInNewTab: vi.fn(),
    openInNewWindow: vi.fn(),
    openRoute: vi.fn(),
    openSessionContextMenu: vi.fn(),
    openDeviceContextMenu: vi.fn(),
    openAI: vi.fn(),
    trashedCount: 0,
    setTrashedCount: vi.fn(),
  };
}

it.each([
  [{ device_id: '' }, 'Evento da rede, sem equipamento.'],
  [{ log_available: false }, 'O log deste equipamento não é lido.'],
  [{ started_at: '2001-01-01T12:00:00Z' }, 'As linhas já saíram (90 dias)'],
])(
  'desabilita Ver no log quando falta um destino com linhas retidas',
  (overrides, reason) => {
    render(
      <EventContextMenu
        target={{ row: fixture(overrides), x: 10, y: 10, restoreFocus: null }}
        onClose={vi.fn()}
        filter={vi.fn()}
      />,
    );
    const log = screen.getByRole('menuitem', {
      name: 'Ver no log do equipamento',
    });
    expect(log).toBeDisabled();
    expect(log).toHaveAttribute('title', reason);
  },
);

it('usa Shift+F10 no evento e abre o log na ficha do equipamento', () => {
  const row = fixture();
  const ws = workspace();
  const open = vi.fn();
  const { rerender } = render(
    <DataTable plain>
      <tbody>
        <tr {...eventRowActions(row, ws, open)}>
          <td>Porta</td>
        </tr>
      </tbody>
    </DataTable>,
  );
  fireEvent.keyDown(screen.getByRole('row'), { key: 'F10', shiftKey: true });
  expect(open).toHaveBeenCalledOnce();
  rerender(
    <WorkspaceContext.Provider value={ws}>
      <EventContextMenu
        target={{ row, x: 10, y: 10, restoreFocus: null }}
        onClose={vi.fn()}
        filter={vi.fn()}
      />
    </WorkspaceContext.Provider>,
  );
  fireEvent.click(
    within(screen.getByRole('menu')).getByRole('menuitem', {
      name: 'Ver no log do equipamento',
    }),
  );
  expect(ws.openRoute).toHaveBeenCalledWith(
    eventRoute({ ...eventDestination(row), log: true }),
  );
});

it('abre Ctrl+clique e botão do meio em aba atrás', () => {
  const row = fixture();
  const ws = workspace();
  render(
    <DataTable plain>
      <tbody>
        <tr {...eventRowActions(row, ws, vi.fn())}>
          <td>Porta</td>
        </tr>
      </tbody>
    </DataTable>,
  );
  fireEvent.click(screen.getByRole('row'), { ctrlKey: true });
  fireEvent(
    screen.getByRole('row'),
    new MouseEvent('auxclick', { button: 1, bubbles: true }),
  );
  const target = eventDestination(row);
  expect(ws.openInNewTab).toHaveBeenCalledTimes(2);
  expect(ws.openInNewTab).toHaveBeenLastCalledWith(
    eventRoute(target),
    target.label,
    false,
  );
});

it('encaminha as ações do equipamento mesmo antes de visitar o inventário', () => {
  const row = fixture();
  const actions = { ping: vi.fn(), terminal: vi.fn() };
  render(
    <DeviceConsoleContext.Provider value={actions}>
      <EventContextMenu
        target={{ row, x: 10, y: 10, restoreFocus: null }}
        onClose={vi.fn()}
        filter={vi.fn()}
      />
    </DeviceConsoleContext.Provider>,
  );
  fireEvent.click(screen.getByRole('menuitem', { name: 'Ping em Roteador' }));
  fireEvent.click(
    screen.getByRole('menuitem', { name: 'Terminal em Roteador' }),
  );
  expect(actions.ping).toHaveBeenCalledWith({
    id: row.device_id,
    name: row.device,
  });
  expect(actions.terminal).toHaveBeenCalledWith({
    id: row.device_id,
    name: row.device,
  });
});
