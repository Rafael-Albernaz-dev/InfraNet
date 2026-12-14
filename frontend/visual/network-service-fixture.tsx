import type { NetworkServiceStatus } from '../src/platform/wails/collector';
import { Desktop } from '../src/app/desktop';
import { ConsoleWorkspace } from '../src/app/console-workspace';
import {
  CollectorContext,
  localCollector,
} from '../src/features/access/collector/collector-context';
import { CollectorJourneyContext } from '../src/features/access/collector/collector-journey-context';
import { NetworkServiceTab } from '../src/features/monitoring/network-service-tab';
import { UNIFIED_INVITE_ERROR } from '../src/features/monitoring/network-service-model';
import { PulsePolicySettings } from '../src/features/equipment/pulse-policy/pulse-policy-settings';
import type { SettingsTab } from '../src/features/access/settings-tabs';

const noop = () => {};
const CFG129_NOW_MS = Date.parse('2026-12-02T15:00:08-03:00');

const SERVER_COLLECTOR = {
  ...localCollector,
  host: '192.0.2.10',
  selected: true,
  connected: true,
  last_response: '2026-12-02T15:00:05-03:00',
  version: '0.8.0',
  equipment_count: 17,
  collection_age: 3,
  machine_name: 'PC-0001',
};

const BASE_LINKED: NetworkServiceStatus = {
  linked: true,
  collector_id: 'col_001',
  key_id: 'key_001',
  account_name: 'Provedor-0001',
  endpoint: 'http://127.0.0.1:18080',
  linked_at: '2026-12-02T18:40:00-03:00',
  linked_by: 'admin-01',
  state: 'OK',
  state_since: '2026-12-02T18:40:00-03:00',
  last_call_at: '2026-12-02T15:00:04-03:00',
  last_status_code: 200,
  last_sessions_at: '2026-12-02T14:59:30-03:00',
  last_sessions_count: 2340,
  last_inventory_at: '2026-12-02T14:12:00-03:00',
  last_inventory_count: 41,
  recent_session_changes_1m: 3,
  queue_size: 0,
  recent_calls: [
    {
      at: '2026-12-02T15:00:04-03:00',
      kind: 'SESSION_CHANGES',
      changes: 1,
      change_login: 'cliente-0007',
      change_kind: 'DOWN',
      status_code: 200,
      duration_ms: 200,
    },
    {
      at: '2026-12-02T15:00:00-03:00',
      kind: 'PULSE',
      status_code: 200,
      duration_ms: 100,
    },
    {
      at: '2026-12-02T14:59:30-03:00',
      kind: 'SESSIONS_SNAPSHOT',
      part: 1,
      parts: 1,
      sessions: 2340,
      status_code: 200,
      duration_ms: 600,
    },
    {
      at: '2026-12-02T14:59:20-03:00',
      kind: 'EVENTS',
      events: 3,
      status_code: 200,
      duration_ms: 200,
    },
    {
      at: '2026-12-02T14:12:00-03:00',
      kind: 'INVENTORY',
      equipment: 41,
      groups: 6,
      links: 38,
      status_code: 200,
      duration_ms: 300,
    },
  ],
};

function networkStatusForScene(scene: string): NetworkServiceStatus {
  if (scene === 'cfg129-rede-fora') {
    return {
      ...BASE_LINKED,
      state: 'FORA_DO_AR',
      state_since: '2026-12-02T14:02:00-03:00',
      next_attempt_at: '2026-12-02T15:02:08-03:00',
      last_status_code: 503,
      pending_sessions_at: '2026-12-02T15:20:00-03:00',
      pending_events: 37,
      pending_session_changes: 12,
      queue_size: 50,
      recent_calls: [
        {
          at: '2026-12-02T15:22:10-03:00',
          kind: 'PULSE',
          status_code: 0,
          duration_ms: 10000,
        },
        {
          at: '2026-12-02T15:20:00-03:00',
          kind: 'SESSIONS_SNAPSHOT',
          part: 1,
          parts: 1,
          sessions: 2338,
          status_code: 503,
          duration_ms: 400,
        },
        {
          at: '2026-12-02T14:01:50-03:00',
          kind: 'SESSION_CHANGES',
          changes: 2,
          status_code: 200,
          duration_ms: 200,
        },
      ],
    };
  }
  if (scene === 'cfg129-rede-revogado') {
    return {
      ...BASE_LINKED,
      state: 'REVOGADO',
      state_since: '2026-12-02T16:10:00-03:00',
      last_status_code: 403,
      pending_events: 12,
      pending_session_changes: 3,
      queue_size: 15,
      recent_calls: [
        {
          at: '2026-12-02T16:10:02-03:00',
          kind: 'PULSE',
          status_code: 403,
          duration_ms: 100,
        },
        {
          at: '2026-12-02T16:09:52-03:00',
          kind: 'PULSE',
          status_code: 200,
          duration_ms: 100,
        },
      ],
    };
  }
  if (scene === 'cfg129-rede-enviando' || scene === 'cfg129-rede-desvincular') {
    return BASE_LINKED;
  }
  return { linked: false, state: 'NAO_VINCULADO', queue_size: 0 };
}

function dialogForScene(scene: string): 'link' | 'unlink' | undefined {
  if (
    scene === 'cfg129-rede-vincular' ||
    scene === 'cfg129-rede-convite-recusado'
  ) {
    return 'link';
  }
  if (scene === 'cfg129-rede-desvincular') return 'unlink';
  return undefined;
}

function settingsTabForScene(scene: string): SettingsTab {
  if (scene.startsWith('r1214-')) return 'pulso';
  return scene === 'cfg129-conta' ? 'conta' : 'rede';
}

export function Cfg129LayoutScene({
  scene,
  theme,
}: {
  scene: string;
  theme: string;
}) {
  const pulse = scene.startsWith('r1214-');
  const isLocal = pulse || scene === 'cfg129-rede-neste-computador';
  const technician =
    scene === 'cfg129-rede-tecnico' || scene.startsWith('r1214-10-');
  const tab = settingsTabForScene(scene);
  const initialDialog = dialogForScene(scene);
  return (
    <CollectorJourneyContext.Provider value={{ open: noop }}>
      <CollectorContext.Provider
        value={{
          status: isLocal ? localCollector : SERVER_COLLECTOR,
          account: technician ? 'tecnico-02' : 'admin-01',
          technician,
          update: noop,
        }}
      >
        <ConsoleWorkspace
          scope={{ profile: 'visual', activation: 'fixture' }}
          theme={theme}
          selected=""
        >
          <Desktop
            page="settings"
            settingsTab={tab}
            theme={theme}
            activeProfile="visual"
            account={technician ? 'Técnico' : 'Administrador'}
            brand={{ name: 'Empresa-0001', accent: 'teal', logo: '' }}
            companies={[{ id: 'visual', name: 'Empresa-0001', count: 5 }]}
            connected
            busy={false}
            error=""
            setTheme={noop}
            navigate={noop}
            create={noop}
            enter={noop}
            logout={noop}
            unavailable={noop}
            security={noop}
            changePassword={async () => true}
            tabBar={
              <div className="ws-abas" role="tablist" aria-label="Abas abertas">
                <span className="ws-aba on" role="tab" aria-selected>
                  <span className="ws-t">Configurações</span>
                </span>
              </div>
            }
            pulsePolicyTab={
              pulse ? (
                <PulsePolicySettings profile="visual" activation="fixture" />
              ) : undefined
            }
            networkServiceTab={
              <NetworkServiceTab
                initial={networkStatusForScene(scene)}
                initialNowMs={CFG129_NOW_MS}
                initialDialog={initialDialog}
                initialLinkEndpoint="http://127.0.0.1:18080"
                initialLinkError={
                  scene === 'cfg129-rede-convite-recusado'
                    ? UNIFIED_INVITE_ERROR
                    : undefined
                }
              />
            }
          />
        </ConsoleWorkspace>
      </CollectorContext.Provider>
    </CollectorJourneyContext.Provider>
  );
}
