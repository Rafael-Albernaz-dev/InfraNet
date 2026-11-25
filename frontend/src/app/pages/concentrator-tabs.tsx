import { DeviceLogTab } from '../../features/equipment/device-log-tab';
import { EquipmentReading } from '../../features/equipment/equipment-reading';
import { EventsView } from '../../features/monitoring/events-view';
import { DeviceMonitoring } from '../../features/pppoe/device-monitoring';
import { PPPoEReadPanel } from '../../features/pppoe/pppoe-diagnostics';
import { DataBlock } from '../../shared/ui/DataBlock';
import { Tabs } from '../../shared/ui/Tabs';
import type { Props } from './equipment-detail';
import { EquipmentInsights } from './equipment-insights';
import { equipmentReadBlocked } from './equipment-query-policy';

const INTERFACE_SUBS = [
  'Interfaces',
  'Portas físicas',
  'Switch',
  'Bridge',
] as const;

const IP_SUBS = [
  'Endereços',
  'Pools',
  'Rotas',
  'DHCP',
  'DNS',
  'Serviços',
] as const;

const SYSTEM_SUBS = [
  'Recursos',
  'Saúde',
  'RouterBOARD e pacotes',
  'Relógio e NTP',
  'Usuários',
] as const;

const LOG_SUBS = ['Log', 'Histórico'] as const;

function resolveSub<T extends readonly string[]>(
  allowed: T,
  current: string,
): T[number] {
  return (allowed as readonly string[]).includes(current)
    ? (current as T[number])
    : allowed[0];
}

function unbuiltConcBlock(title: string) {
  return (
    <DataBlock
      title={title}
      source="SSH"
      data={{ state: 'unbuilt', slice: 'L-CONC-B' }}
    />
  );
}

function renderInterfacesSub(
  sub: (typeof INTERFACE_SUBS)[number],
  p: Props,
  blocked: boolean,
) {
  if (sub === 'Interfaces') {
    return (
      <>
        {p.selected.result ? (
          <EquipmentReading
            device={p.selected}
            focus={false}
            section="interfaces"
          />
        ) : (
          <DataBlock
            title="Interfaces"
            source="SSH"
            data={{
              state: 'unread',
              action: () => void p.startOperation('query', p.selected),
              disabled: blocked,
            }}
          />
        )}
        <PPPoEReadPanel
          profile={p.profile}
          activation={p.activation}
          device={p.selected}
          observation=""
          rows={[]}
          health
          healthView="uplinks"
          blocked={blocked}
        />
      </>
    );
  }
  if (sub === 'Portas físicas') {
    return (
      <EquipmentInsights
        profile={p.profile}
        activation={p.activation}
        device={p.selected}
        blocked={blocked}
      />
    );
  }
  return unbuiltConcBlock(sub);
}

export function ConcentratorInterfacesTab({
  p,
  subTab,
  onSubTab,
}: {
  p: Props;
  subTab: string;
  onSubTab: (next: string) => void;
}) {
  const sub = resolveSub(INTERFACE_SUBS, subTab);
  const blocked = equipmentReadBlocked(p) || !p.selected.fingerprint;
  return (
    <>
      <Tabs
        label="Interfaces"
        sub
        items={INTERFACE_SUBS.map((s) => [s, s])}
        value={sub}
        onChange={onSubTab}
      />
      {renderInterfacesSub(sub, p, blocked)}
    </>
  );
}

export function ConcentratorIPTab({
  p,
  subTab,
  onSubTab,
}: {
  p: Props;
  subTab: string;
  onSubTab: (next: string) => void;
}) {
  const sub = resolveSub(IP_SUBS, subTab);
  const blocked = equipmentReadBlocked(p) || !p.selected.fingerprint;
  return (
    <>
      <Tabs
        label="IP"
        sub
        items={IP_SUBS.map((s) => [s, s])}
        value={sub}
        onChange={onSubTab}
      />
      {sub === 'Pools' ? (
        <PPPoEReadPanel
          profile={p.profile}
          activation={p.activation}
          device={p.selected}
          observation=""
          rows={[]}
          health
          healthView="pools"
          blocked={blocked}
        />
      ) : (
        unbuiltConcBlock(sub)
      )}
    </>
  );
}

export function ConcentratorFirewallTab() {
  return unbuiltConcBlock('Firewall');
}

export function ConcentratorSistemaTab({
  subTab,
  onSubTab,
}: {
  subTab: string;
  onSubTab: (next: string) => void;
}) {
  const sub = resolveSub(SYSTEM_SUBS, subTab);
  return (
    <>
      <Tabs
        label="Sistema"
        sub
        items={SYSTEM_SUBS.map((s) => [s, s])}
        value={sub}
        onChange={onSubTab}
      />
      {unbuiltConcBlock(sub)}
    </>
  );
}

export function ConcentratorMonitoringTab({ p }: { p: Props }) {
  return (
    <DeviceMonitoring
      profile={p.profile}
      activation={p.activation}
      device={p.selected}
    />
  );
}

export function EquipmentLogSection({
  p,
  subTab,
  onSubTab,
}: {
  p: Props;
  subTab: string;
  onSubTab: (next: string) => void;
}) {
  const sub = resolveSub(LOG_SUBS, subTab);
  return (
    <>
      <Tabs
        label="Log"
        sub
        items={LOG_SUBS.map((s) => [s, s])}
        value={sub}
        onChange={onSubTab}
      />
      {sub === 'Histórico' ? (
        <EventsView
          profile={p.profile}
          activation={p.activation}
          connected={p.connected}
          deviceId={p.selected.id}
          openEquipment={p.openById}
        />
      ) : (
        <DeviceLogTab
          profile={p.profile}
          activation={p.activation}
          device={p.selected}
          connected={p.connected}
        />
      )}
    </>
  );
}
