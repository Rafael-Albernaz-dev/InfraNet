import { fireEvent, render, screen } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import { Settings } from './desktop-pages';
import { formatWorkspaceRoute, parseWorkspaceRoute } from './workspace-route';
import {
  CollectorContext,
  localCollector,
} from '../features/access/collector/collector-context';
import type { DesktopProps } from '../features/access/desktop-model';

const noop = () => {};

function baseProps(overrides?: Partial<DesktopProps>): DesktopProps {
  return {
    page: 'settings',
    navigate: noop,
    brand: { name: 'Empresa-0001', accent: 'teal', logo: '' },
    account: 'admin-01',
    theme: 'light',
    setTheme: noop,
    connected: true,
    busy: false,
    companies: [{ id: 'c1', name: 'Empresa-0001', count: 1 }],
    activeProfile: 'c1',
    create: noop,
    enter: noop,
    logout: noop,
    security: noop,
    changePassword: async () => true,
    unavailable: noop,
    collectorHealthCard: <div>Card Saúde</div>,
    collectorHealth: <div>Tabela Saúde</div>,
    networkServiceTab: <div>Aba Serviço de Rede</div>,
    ...overrides,
  };
}

describe('Settings tabs and routing', () => {
  it('shows 7 tabs for admin on collector without Alertas', () => {
    render(
      <CollectorContext.Provider
        value={{
          status: { ...localCollector, selected: true, connected: true },
          account: 'admin-01',
          technician: false,
          update: noop,
        }}
      >
        <Settings p={baseProps()} />
      </CollectorContext.Provider>,
    );
    const tabs = screen.getAllByRole('tab').map((el) => el.textContent);
    expect(tabs).toEqual([
      'Conta',
      'Coletor',
      'Saúde da coleta',
      'Ping e leitura',
      'Serviço de Rede',
      'Inteligência artificial',
      'Usuários',
    ]);
    expect(screen.getByText('Código de recuperação')).toBeTruthy();
  });

  it('hides Saúde da coleta and Usuários in local PC mode', () => {
    render(
      <CollectorContext.Provider
        value={{
          status: localCollector,
          account: 'admin-01',
          technician: false,
          update: noop,
        }}
      >
        <Settings p={baseProps()} />
      </CollectorContext.Provider>,
    );
    const tabs = screen.getAllByRole('tab').map((el) => el.textContent);
    expect(tabs).toEqual([
      'Conta',
      'Coletor',
      'Ping e leitura',
      'Serviço de Rede',
      'Inteligência artificial',
    ]);
  });

  it('hides Usuários and Código de recuperação for technician', () => {
    render(
      <CollectorContext.Provider
        value={{
          status: { ...localCollector, selected: true, connected: true },
          account: 'tecnico-02',
          technician: true,
          update: noop,
        }}
      >
        <Settings p={baseProps()} />
      </CollectorContext.Provider>,
    );
    const tabs = screen.getAllByRole('tab').map((el) => el.textContent);
    expect(tabs).toEqual([
      'Conta',
      'Coletor',
      'Saúde da coleta',
      'Ping e leitura',
      'Serviço de Rede',
      'Inteligência artificial',
    ]);
    expect(screen.queryByText('Código de recuperação')).toBeNull();
  });

  it('switches tabs via onSettingsTab and maps legacy saude route', () => {
    const onSettingsTab = vi.fn();
    render(
      <CollectorContext.Provider
        value={{
          status: { ...localCollector, selected: true, connected: true },
          account: 'admin-01',
          technician: false,
          update: noop,
        }}
      >
        <Settings p={baseProps({ onSettingsTab })} />
      </CollectorContext.Provider>,
    );
    fireEvent.click(screen.getByRole('tab', { name: 'Serviço de Rede' }));
    expect(onSettingsTab).toHaveBeenCalledWith('rede');
    expect(screen.getByText('Aba Serviço de Rede')).toBeTruthy();

    expect(parseWorkspaceRoute('saude')).toEqual({
      page: 'settings',
      settingsTab: 'saude',
    });
    expect(parseWorkspaceRoute('config/pulso')).toEqual({
      page: 'settings',
      settingsTab: 'pulso',
    });
    expect(parseWorkspaceRoute('config/ia')).toEqual({
      page: 'settings',
      settingsTab: 'ia',
    });
    expect(
      formatWorkspaceRoute({ route: 'settings', settingsTab: 'rede' }),
    ).toBe('config/rede');
    expect(formatWorkspaceRoute({ route: 'saude' })).toBe('config/saude');
  });
});
