import { useEffect, useState } from 'react';
import {
  equipmentAPI,
  type Device,
} from '../../features/equipment/equipment-api';
import { AllLogsView } from '../../features/monitoring/all-logs-view';
import { EventsView } from '../../features/monitoring/events-view';
import { PPPHistoryPanel } from '../../features/pppoe/ppp-history-panel';
import { PageHeader } from '../../shared/ui/PageHeader';
import { WorkspaceTitle } from '../../shared/ui/WorkspaceTitle';
import type { EventsSubPage } from '../navigation-controls';
import './events-page.css';

function useProfileDevices(
  profile: string,
  activation: string,
  active: boolean,
) {
  const [devices, setDevices] = useState<Device[]>([]);
  useEffect(() => {
    if (!active || !profile) return;
    let alive = true;
    void equipmentAPI
      .list(profile, activation, '', 0, false)
      .then((res) => {
        if (
          alive &&
          res.code === 'OK' &&
          res.profile_id === profile &&
          res.activation_id === activation
        ) {
          setDevices(res.data?.devices || []);
        }
      })
      .catch(() => {
        // Keep last known device list when offline.
      });
    return () => {
      alive = false;
    };
  }, [profile, activation, active]);
  return devices;
}

function renderEventsSubPage(p: {
  profile: string;
  activation: string;
  connected: boolean;
  sub: EventsSubPage;
  devices: Device[];
  openEquipment: (id: string) => void;
  initialDeviceId?: string;
}) {
  if (p.sub === 'drops') {
    return (
      <div className="events-drops">
        <PageHeader title="Quedas PPP" />
        <p className="muted">
          Quedas de todos os concentradores. As de um só: ficha dele › PPP ›
          Histórico.
        </p>
        <PPPHistoryPanel
          profile={p.profile}
          activation={p.activation}
          devices={p.devices}
          openEquipment={p.openEquipment}
          active
        />
      </div>
    );
  }
  if (p.sub === 'logs') {
    return (
      <AllLogsView
        profile={p.profile}
        activation={p.activation}
        connected={p.connected}
        openEquipment={p.openEquipment}
      />
    );
  }
  return (
    <EventsView
      profile={p.profile}
      activation={p.activation}
      connected={p.connected}
      openEquipment={p.openEquipment}
      initialDeviceId={p.initialDeviceId}
    />
  );
}

export function EventsPage(p: {
  profile: string;
  activation: string;
  connected: boolean;
  sub: EventsSubPage;
  openEquipment: (id: string) => void;
  initialDeviceId?: string;
}) {
  const devices = useProfileDevices(p.profile, p.activation, p.sub === 'drops');
  return (
    <>
      <WorkspaceTitle title="Eventos" />
      {renderEventsSubPage({ ...p, devices })}
    </>
  );
}
