import { useCallback, useState } from 'react';
import { CollectorHealthPage } from '../features/monitoring/collector-health-page';
import { PulsePolicySettings } from '../features/equipment/pulse-policy/pulse-policy-settings';
import { AIDiagPage } from '../features/aidiag/ai-diag-page';
import type { Page, RouteName } from '../features/access/desktop-model';
import type { SettingsTab } from '../features/access/settings-tabs';

export function useSettingsTabState(
  route: RouteName,
  setPage: (p: Page) => void,
) {
  const [settingsTab, setSettingsTab] = useState<SettingsTab>('conta');
  const openSettingsTab = useCallback(
    (tab: SettingsTab) => {
      setSettingsTab(tab);
      setPage('settings');
    },
    [setPage],
  );
  return {
    settingsTab: route === 'saude' ? ('saude' as const) : settingsTab,
    setSettingsTab,
    openSettingsTab,
  };
}

export function useDeviceEventsLink(props: {
  setEventsSub: (sub: 'general') => void;
  setPage: (page: Page) => void;
}) {
  const [eventsDeviceId, setEventsDeviceId] = useState('');
  const openDeviceEvents = (id: string) => {
    setEventsDeviceId(id);
    props.setEventsSub('general');
    props.setPage('events');
  };
  return { eventsDeviceId, openDeviceEvents };
}

export function renderSidePages(
  props: {
    route: RouteName;
    setPage: (page: Page) => void;
    session: { view: { profile_id: string; activation_id: string } };
  },
  ws: {
    aiScope: string;
    setAIScope: (scope: string) => void;
    settingsTab: SettingsTab;
    openSettingsTab: (tab: SettingsTab) => void;
    openDeviceEvents: (id: string) => void;
  },
  openEquipment: (id: string) => void,
) {
  const { route, setPage, session } = props;
  const { view } = session;
  const showHealth =
    route === 'saude' || (route === 'settings' && ws.settingsTab === 'saude');
  return {
    pulsePolicyTab:
      route === 'settings' && ws.settingsTab === 'pulso' ? (
        <PulsePolicySettings
          key={`${view.profile_id}|${view.activation_id}`}
          profile={view.profile_id}
          activation={view.activation_id}
          openEquipment={openEquipment}
        />
      ) : undefined,
    collectorHealth: showHealth ? (
      <CollectorHealthPage
        embedded
        openEquipment={openEquipment}
        openDeviceEvents={ws.openDeviceEvents}
      />
    ) : undefined,
    ai:
      route === 'ai' ? (
        <AIDiagPage
          key={`${view.profile_id}|${view.activation_id}|${ws.aiScope}`}
          profile={view.profile_id}
          activation={view.activation_id}
          scope={ws.aiScope}
          onClearScope={() => ws.setAIScope('')}
          onOpenEvents={() => setPage('events')}
          onConfigure={() => ws.openSettingsTab('ia')}
        />
      ) : undefined,
  };
}
