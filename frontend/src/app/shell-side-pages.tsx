import { useState } from 'react';
import { CollectorHealthPage } from '../features/monitoring/collector-health-page';
import { AIDiagPage } from '../features/aidiag/ai-diag-page';
import type { Page, RouteName } from '../features/access/desktop-model';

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
    openDeviceEvents: (id: string) => void;
  },
  openEquipment: (id: string) => void,
) {
  const { route, setPage, session } = props;
  const { view } = session;
  return {
    collectorHealth:
      route === 'saude' ? (
        <CollectorHealthPage
          onBack={() => setPage('settings')}
          openEquipment={openEquipment}
          openDeviceEvents={ws.openDeviceEvents}
        />
      ) : undefined,
    ai:
      route === 'ai' ? (
        <AIDiagPage
          key={`${view.profile_id}|${view.activation_id}`}
          profile={view.profile_id}
          activation={view.activation_id}
          scope={ws.aiScope}
          onClearScope={() => ws.setAIScope('')}
          onOpenEvents={() => setPage('events')}
          onConfigure={() => setPage('settings')}
        />
      ) : undefined,
  };
}
