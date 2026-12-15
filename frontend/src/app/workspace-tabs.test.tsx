import { useState } from 'react';
import {
  act,
  renderHook,
  fireEvent,
  render,
  screen,
} from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { useWorkspaceTabs } from './use-workspace-tabs';
import { WorkspaceTabBar } from './workspace-tabs';
import { DeviceNoteDialog } from '../features/inventory/workspace-dialogs';
import { isDeviceInMaintenance } from '../features/inventory/inventory-columns';
import type { Device } from '../features/equipment/equipment-api';

function TabsHarness(p: {
  profileId: string;
  initialRoute?: string;
  isSecondary?: boolean;
  onMoveToWindow?: (route: string) => void;
}) {
  const [root, setRoot] = useState<HTMLDivElement | null>(null);
  const nav = vi.fn();
  const ws = useWorkspaceTabs({
    profileId: p.profileId,
    currentRoute: p.initialRoute || 'equipamentos',
    currentLabel: 'Equipamentos',
    isSecondary: Boolean(p.isSecondary),
    authenticated: true,
    navigateRoute: nav,
    doc: root?.ownerDocument,
  });
  return (
    <div ref={setRoot}>
      <button
        type="button"
        onClick={() => ws.openTab('ficha/eq-1', 'AP-NORTE')}
      >
        Abrir AP
      </button>
      <button
        type="button"
        onClick={() => ws.openTab('ficha/eq-2', 'CCR-CENTRO')}
      >
        Abrir CCR
      </button>
      <WorkspaceTabBar
        tabs={ws.tabs}
        activeIndex={ws.activeIndex}
        closedCount={ws.closedCount}
        onSelect={ws.selectTab}
        onClose={ws.closeTab}
        onCloseOthers={ws.closeOtherTabs}
        onReopenClosed={ws.reopenClosedTab}
        onMoveToWindow={(i) => {
          const t = ws.tabs[i];
          if (!t) return;
          ws.closeTab(i);
          p.onMoveToWindow?.(t.route);
        }}
      />
    </div>
  );
}

describe('workspace tabs, note validation, and maintenance expiry', () => {
  beforeEach(() => {
    localStorage.clear();
  });

  it('restores saved tabs per company on reopen and isolates companies', () => {
    const first = render(<TabsHarness profileId="company-a" />);
    fireEvent.click(screen.getByRole('button', { name: 'Abrir AP' }));
    fireEvent.click(screen.getByRole('button', { name: 'Abrir CCR' }));
    expect(screen.getAllByRole('tab')).toHaveLength(3);
    first.unmount();

    const reopened = render(<TabsHarness profileId="company-a" />);
    expect(screen.getAllByRole('tab')).toHaveLength(3);
    expect(screen.getByRole('tab', { name: /AP-NORTE/ })).toBeVisible();
    reopened.unmount();

    render(<TabsHarness profileId="company-b" />);
    expect(screen.getAllByRole('tab')).toHaveLength(1);
    expect(screen.queryByRole('tab', { name: /AP-NORTE/ })).toBeNull();
  });

  it('closes tab with × or middle click and reopens with Ctrl+Shift+T', () => {
    const { baseElement } = render(<TabsHarness profileId="company-a" />);
    fireEvent.click(screen.getByRole('button', { name: 'Abrir AP' }));
    expect(screen.getAllByRole('tab')).toHaveLength(2);

    fireEvent.click(
      screen.getByRole('button', { name: 'Fechar aba AP-NORTE' }),
    );
    expect(screen.getAllByRole('tab')).toHaveLength(1);

    fireEvent.keyDown(baseElement.ownerDocument.defaultView!, {
      key: 'T',
      ctrlKey: true,
      shiftKey: true,
    });
    expect(screen.getAllByRole('tab')).toHaveLength(2);
    expect(screen.getByRole('tab', { name: /AP-NORTE/ })).toBeVisible();
  });

  it('rejects 501-char note with error without truncating or calling onSave', async () => {
    const onSave = vi.fn().mockResolvedValue(null);
    const onClose = vi.fn();
    render(
      <DeviceNoteDialog
        device={{
          id: 'eq-1',
          name: 'AP-NORTE',
          address: '192.0.2.20',
          revision: 1,
          active: true,
          inMaintenance: false,
        }}
        busy={false}
        onSave={onSave}
        onClose={onClose}
      />,
    );
    const area = screen.getByRole('textbox');
    fireEvent.change(area, { target: { value: 'á'.repeat(501) } });
    fireEvent.click(screen.getByRole('button', { name: 'Salvar' }));
    expect(await screen.findByRole('alert')).toHaveTextContent(/500/);
    expect(onSave).not.toHaveBeenCalled();
  });

  it('clears maintenance badge automatically at deadline without user action', () => {
    const deadline = '2026-11-27T15:00:00Z';
    const dev = {
      id: 'eq-1',
      name: 'AP-SUL',
      maintenance: { until: deadline, reason: 'troca' },
    } as Device;
    expect(isDeviceInMaintenance(dev, Date.parse('2026-11-27T14:59:59Z'))).toBe(
      true,
    );
    expect(isDeviceInMaintenance(dev, Date.parse(deadline))).toBe(false);
  });
});

it('reuses the same session view across observations and keeps different concentrators separate', () => {
  const { result } = renderHook(() =>
    useWorkspaceTabs({
      profileId: 'session-tabs',
      currentRoute: 'equipamentos',
      currentLabel: 'Equipamentos',
      authenticated: true,
      isSecondary: false,
      navigateRoute: vi.fn(),
    }),
  );
  act(() => result.current.openTab('sessao/teste?device=a&obs=1&aba=Enlace'));
  act(() =>
    result.current.openTab(
      'sessao/teste?device=a&obs=2&aba=Enlace',
      undefined,
      true,
    ),
  );
  expect(result.current.tabs).toHaveLength(2);
  expect(result.current.activeIndex).toBe(1);
  expect(result.current.tabs[1].route).toContain('obs=2');
  act(() => result.current.openTab('sessao/teste?device=b&obs=2&aba=Enlace'));
  act(() => result.current.openTab('sessao/teste?device=a&obs=2'));
  expect(result.current.tabs).toHaveLength(4);
});
