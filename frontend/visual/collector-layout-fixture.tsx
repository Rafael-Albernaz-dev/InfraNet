import type { SettingsTab } from '../src/features/access/settings-tabs';
import {
  CollectorContext,
  localCollector,
} from '../src/features/access/collector/collector-context';
import {
  CollectorJoinScreen,
  CollectorProvisionalScreen,
} from '../src/features/access/collector/collector-login';
import { AccessScreen } from '../src/features/access/access-screen';
import { Desktop, type Page, type DesktopProps } from '../src/app/desktop';
import { ConsoleWorkspace } from '../src/app/console-workspace';
import { EventsPage } from '../src/app/pages/events-page';
import { CollectorHealthCard } from '../src/features/monitoring/collector-health-card';
import { CollectorHealthPage } from '../src/features/monitoring/collector-health-page';
import type { CollectorStatus } from '../src/platform/wails/collector';
import { useState, type ReactNode } from 'react';
import { CollectorJourneyScene } from './collector-journey-scene';
import { collectorHealthFixture } from './collector-health-fixture-data';
import {
  NetworkPulse,
  emptyNetworkPulse,
} from '../src/features/equipment/network-pulse-context';

const noop = () => {};
const stamp = '2026-11-30T13:12:00-03:00';
const info: CollectorStatus = {
  code: 'OK',
  host: '192.0.2.10',
  selected: true,
  connected: true,
  migration_open: false,
  last_response: stamp,
  migrated_at: '2026-11-30T10:12:00-03:00',
  version: '0.8.0',
  equipment_count: 17,
  collection_age: 3,
  machine_name: 'PC-0001',
  company_name: 'Empresa-0001',
};

export function CollectorLayoutScene(p: {
  scene: string;
  theme: string;
  inventory: ReactNode;
}) {
  if (p.scene === 'collector-1b-no-network')
    return <CollectorOfflineLayout {...p} />;
  if (
    p.scene.startsWith('collector-1b-') &&
    p.scene !== 'collector-1b-settings'
  )
    return <CollectorJourneyScene scene={p.scene} theme={p.theme} />;
  if (p.scene === 'collector-migrate')
    return <CollectorJourneyScene scene={p.scene} theme={p.theme} />;
  switch (p.scene) {
    case 'collector-join':
    case 'collector-invite-expired':
      return (
        <CollectorJoinScreen
          theme={p.theme}
          busy={false}
          error={
            p.scene === 'collector-invite-expired'
              ? 'CÓDIGO VENCIDO OU JÁ USADO · peça outro ao administrador'
              : ''
          }
          join={noop}
          back={noop}
        />
      );
    case 'collector-new-password':
      return (
        <CollectorProvisionalScreen
          theme={p.theme}
          busy={false}
          error=""
          user="tecnico-02"
          save={noop}
        />
      );
    case 'collector-login':
      return (
        <AccessScreen
          theme={p.theme}
          setTheme={noop}
          setup={false}
          busy={false}
          connected
          error=""
          recovery=""
          acknowledge={noop}
          submit={noop}
          collectorHost={info.host}
          joinCollector={noop}
        />
      );
    default:
      return <CollectorDesktopLayout {...p} />;
  }
}

function CollectorOfflineLayout(p: {
  scene: string;
  theme: string;
  inventory: ReactNode;
}) {
  const [lastGoodAt] = useState(() => performance.now());
  const reading = {
    ...emptyNetworkPulse,
    network: 'no_response',
    since: stamp,
    reason: 'gateway_silent',
  };
  return (
    <NetworkPulse.Provider
      value={{
        pulse: reading.network,
        reading,
        lastGoodAt,
        publish: noop,
        register: () => noop,
      }}
    >
      <CollectorDesktopLayout {...p} />
    </NetworkPulse.Provider>
  );
}

function collectorSettingsTab(scene: string): SettingsTab {
  if (scene === 'collector-1b-settings') return 'coletor';
  if (
    scene === 'collector-health-card' ||
    scene === 'collector-health-page' ||
    scene === 'collector-health-problem'
  ) {
    return 'saude';
  }
  if (scene === 'collector-technician') return 'conta';
  return 'usuarios';
}

function CollectorDesktopLayout(p: {
  scene: string;
  theme: string;
  inventory: ReactNode;
}) {
  const status = collectorSceneStatus(p.scene);
  const technician = p.scene === 'collector-technician';
  const page = collectorPage(p.scene);
  const account = technician ? 'tecnico-02' : 'admin-01';
  const [settingsTab, setSettingsTab] = useState<SettingsTab>(() =>
    collectorSettingsTab(p.scene),
  );
  const unlinkedNS = { linked: false, state: 'NAO_VINCULADO', queue_size: 0 };
  return (
    <CollectorContext.Provider
      value={{ status, account, technician, update: noop }}
    >
      <ConsoleWorkspace
        scope={{ profile: 'visual', activation: 'fixture' }}
        theme={p.theme}
        selected=""
      >
        <Desktop
          {...collectorDesktopProps(p.theme, page)}
          settingsTab={settingsTab}
          onSettingsTab={setSettingsTab}
          inventory={p.inventory}
          tabBar={
            page === 'settings' || page === 'saude' ? (
              <div className="ws-abas" role="tablist" aria-label="Abas abertas">
                <span className="ws-aba on" role="tab" aria-selected>
                  <span className="ws-t">{collectorPageTitle(page)}</span>
                </span>
              </div>
            ) : (
              <div className="ws-tabs">
                <span className="ws-tab active">
                  {collectorPageTitle(page)}
                </span>
              </div>
            )
          }
          events={
            <EventsPage
              profile="visual"
              activation="fixture"
              connected
              sub="general"
              openEquipment={noop}
            />
          }
          collectorHealthCard={
            <CollectorHealthCard
              selected={status.selected}
              initial={collectorHealthFixture}
              initialNetworkService={unlinkedNS}
            />
          }
          collectorHealth={
            <CollectorHealthPage
              embedded
              openEquipment={noop}
              openDeviceEvents={noop}
              initial={collectorHealthFixture}
              initialOnlyProblem={p.scene === 'collector-health-problem'}
            />
          }
        />
      </ConsoleWorkspace>
    </CollectorContext.Provider>
  );
}

function collectorSceneStatus(scene: string) {
  if (scene === 'collector-offline') {
    return {
      ...info,
      last_response: '2026-11-30T14:02:00-03:00',
      connected: false,
    };
  }
  if (scene === 'collector-migrate') {
    return { ...localCollector, migration_open: true };
  }
  if (scene === 'collector-1b-settings') {
    return {
      ...info,
      host: '192.0.2.10:22',
      fingerprint: 'SHA256:Q2xhdWRlRXhlbXBsb0ZpbmdlcnByaW50MDAw',
      other_companies: 2,
    };
  }
  if (
    scene === 'collector-settings' ||
    scene === 'collector-invite' ||
    scene === 'collector-invite-code' ||
    scene === 'collector-reset'
  ) {
    return {
      ...info,
      host: '192.0.2.10:22',
      migration_open: true,
      migrated_at: '',
    };
  }
  if (scene === 'collector-technician')
    return { ...info, machine_name: 'PC-0002' };
  return info;
}

function collectorPage(scene: string): Page {
  switch (scene) {
    case 'collector-offline':
    case 'collector-1b-no-network':
      return 'equipment';
    case 'collector-events':
    case 'collector-health-event':
      return 'events';
    case 'collector-health-page':
    case 'collector-health-problem':
      return 'saude';
    default:
      return 'settings';
  }
}

function collectorPageTitle(page: Page) {
  if (page === 'events') return 'Eventos';
  if (page === 'settings') return 'Configurações';
  if (page === 'saude') return 'Saúde da coleta';
  return 'Equipamentos';
}

function collectorDesktopProps(theme: string, page: Page): DesktopProps {
  return {
    page,
    theme,
    activeProfile: 'visual',
    account: 'Administrador',
    brand: { name: 'Empresa-0001', accent: 'teal', logo: '' },
    companies: [{ id: 'visual', name: 'Empresa-0001', count: 5 }],
    connected: true,
    busy: false,
    error: '',
    setTheme: noop,
    navigate: noop,
    create: noop,
    enter: noop,
    logout: noop,
    unavailable: noop,
    security: noop,
    changePassword: async () => true,
  };
}
