import { useContext } from 'react';
import { ConcentratorRead } from '../../features/pppoe/pppoe-diag-concentrator-read';
import {
  FirewallAddressLists,
  FirewallRules,
} from '../../features/concentrator/concentrator-firewall';
import {
  ConcentratorBridge,
  ConcentratorDHCP,
  ConcentratorPhysical,
  ConcentratorSwitch,
} from '../../features/concentrator/concentrator-network-tables';
import {
  ConcentratorHistory,
  ConcentratorLicense,
} from '../../features/concentrator/concentrator-system-inventory';
import { ConcentratorResourceSections } from './concentrator-resource-sections';
import { RadioRoles } from '../../features/equipment/radio-contract';
import {
  ConcentratorAddresses,
  ConcentratorDNS,
  ConcentratorPools,
  ConcentratorRoutes,
} from '../../features/concentrator/concentrator-ip';
import { ConcentratorServices } from '../../features/concentrator/concentrator-services';
import {
  ConcentratorBoard,
  ConcentratorClock,
  ConcentratorHealth,
  ConcentratorUsers,
} from '../../features/concentrator/concentrator-system';
import { EventLogContext } from './event-log-context';
import { EventDetailPage } from './event-detail-page';
import { DeviceLogTab } from '../../features/equipment/device-log-tab';
import { EquipmentReading } from '../../features/equipment/equipment-reading';
import { EventsView } from '../../features/monitoring/events-view';
import { DeviceMonitoring } from '../../features/pppoe/device-monitoring';
import { PPPoEReadPanel } from '../../features/pppoe/pppoe-diagnostics';
import { DataBlock } from '../../shared/ui/DataBlock';
import { Tabs } from '../../shared/ui/Tabs';
import { deviceRoute, TabNavContext } from '../../shared/workspace-context';
import type { Props } from './equipment-detail';
import {
  equipmentReadBlocked,
  equipmentReadBlockReason,
} from './equipment-query-policy';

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
  'Alterações',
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

function concentratorReader(p: Props) {
  return {
    profile: p.profile,
    activation: p.activation,
    device: p.selected,
    blockReason: equipmentReadBlockReason(p),
  };
}

export function ConcentratorLicenseSection({ p }: { p: Props }) {
  return (
    <ConcentratorRead
      {...concentratorReader(p)}
      scope="conc-license"
      title="Licença"
      embedded
    >
      {(result) => <ConcentratorLicense result={result} />}
    </ConcentratorRead>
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
    const read = concentratorReader(p);
    return (
      <ConcentratorRead {...read} scope="conc-physical" title={sub} embedded>
        {(result) => <ConcentratorPhysical result={result} read={read} />}
      </ConcentratorRead>
    );
  }
  const view =
    sub === 'Switch'
      ? (['conc-switch', ConcentratorSwitch] as const)
      : (['conc-bridge', ConcentratorBridge] as const);
  return <ConcSubRead p={p} title={sub} view={view} />;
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
    <TabNavContext.Provider
      value={(tabId, tabTitle) => ({
        title: `${p.selected.name} › Interfaces › ${tabTitle}`,
        route: deviceRoute(p.selected.id, 'Interfaces', tabId),
        label: `${p.selected.name} · ${tabTitle}`,
        aiScope: p.selected.name,
      })}
    >
      <Tabs
        label="Interfaces"
        sub
        items={INTERFACE_SUBS.map((s) => [s, s])}
        value={sub}
        onChange={onSubTab}
      />
      {renderInterfacesSub(sub, p, blocked)}
    </TabNavContext.Provider>
  );
}

const concIPViews = {
  Endereços: ['conc-addresses', ConcentratorAddresses],
  Pools: ['conc-pools', ConcentratorPools],
  Rotas: ['conc-routes', ConcentratorRoutes],
  DHCP: ['conc-dhcp', ConcentratorDHCP],
  DNS: ['conc-dns', ConcentratorDNS],
  Serviços: ['conc-services', ConcentratorServices],
} as const;

const concSystemViews = {
  Saúde: ['conc-health', ConcentratorHealth],
  'RouterBOARD e pacotes': ['conc-board', ConcentratorBoard],
  'Relógio e NTP': ['conc-clock', ConcentratorClock],
  Usuários: ['conc-users', ConcentratorUsers],
  Alterações: ['conc-history', ConcentratorHistory],
} as const;

type SheetSubProps = {
  p: Props;
  subTab: string;
  onSubTab: (next: string) => void;
  openAccess?: () => void;
};

export function ConcentratorIPTab({ p, subTab, onSubTab }: SheetSubProps) {
  const ap = p.selected.role === RadioRoles.ap;
  const subs = ap
    ? (['Endereços', 'Rotas', 'DNS', 'Serviços'] as const)
    : IP_SUBS;
  const sub = resolveSub(subs, subTab);
  return (
    <TabNavContext.Provider
      value={(tabId, tabTitle) => ({
        title: `${p.selected.name} › IP › ${tabTitle}`,
        route: deviceRoute(p.selected.id, 'IP', tabId),
        label: `${p.selected.name} · ${tabTitle}`,
        aiScope: p.selected.name,
      })}
    >
      <Tabs
        label="IP"
        sub
        items={subs.map((s) => [s, s])}
        value={sub}
        onChange={onSubTab}
      />
      {renderIPSub(p, sub)}
    </TabNavContext.Provider>
  );
}

function renderIPSub(p: Props, sub: (typeof IP_SUBS)[number]) {
  if (p.selected.role === 'concentrator' || p.selected.role === RadioRoles.ap)
    return <ConcSubRead p={p} title={sub} view={concIPViews[sub]} />;
  if (sub === 'Pools')
    return (
      <PPPoEReadPanel
        profile={p.profile}
        activation={p.activation}
        device={p.selected}
        observation=""
        rows={[]}
        health
        healthView="pools"
        blocked={equipmentReadBlocked(p) || !p.selected.fingerprint}
      />
    );
  return (
    <DataBlock
      title={sub}
      source="SSH"
      data={{ state: 'not-supported', resource: sub }}
    />
  );
}

function ConcSubRead({
  p,
  title,
  view,
  openAccess,
}: {
  p: Props;
  title: string;
  openAccess?: () => void;
  view:
    | (typeof concIPViews)[keyof typeof concIPViews]
    | (typeof concSystemViews)[keyof typeof concSystemViews]
    | readonly ['conc-switch', typeof ConcentratorSwitch]
    | readonly ['conc-bridge', typeof ConcentratorBridge];
}) {
  const [scope, View] = view;
  return (
    <ConcentratorRead
      {...concentratorReader(p)}
      scope={scope}
      secondary={scope === 'conc-users' ? 'conc-users-live' : undefined}
      title={title}
    >
      {(result, live, stale) => (
        <View
          result={result}
          live={live}
          stale={stale}
          openAccess={openAccess}
        />
      )}
    </ConcentratorRead>
  );
}

const FIREWALL_SUBS = ['Filter', 'NAT', 'Mangle', 'Address Lists'] as const;

export function ConcentratorFirewallTab({
  p,
  subTab,
  onSubTab,
}: SheetSubProps) {
  const sub = resolveSub(FIREWALL_SUBS, subTab);
  const read = concentratorReader(p);
  return (
    <TabNavContext.Provider
      value={(tabId, tabTitle) => ({
        title: `${p.selected.name} › Firewall › ${tabTitle}`,
        route: deviceRoute(p.selected.id, 'Firewall', tabId),
        label: `${p.selected.name} · ${tabTitle}`,
        aiScope: p.selected.name,
      })}
    >
      <Tabs
        label="Firewall"
        sub
        items={FIREWALL_SUBS.map((s) => [s, s])}
        value={sub}
        onChange={onSubTab}
      />
      {sub === 'Address Lists' ? (
        <FirewallAddressLists read={read} />
      ) : (
        <FirewallRules read={read} tab={sub} />
      )}
    </TabNavContext.Provider>
  );
}

export function ConcentratorSistemaTab({
  p,
  subTab,
  onSubTab,
  openAccess,
}: SheetSubProps) {
  if (p.selected.role === 'edge')
    return <ConcSubRead p={p} title="Saúde" view={concSystemViews.Saúde} />;
  const sub = resolveSub(SYSTEM_SUBS, subTab);
  return (
    <TabNavContext.Provider
      value={(tabId, tabTitle) => ({
        title: `${p.selected.name} › Sistema › ${tabTitle}`,
        route: deviceRoute(p.selected.id, 'Sistema', tabId),
        label: `${p.selected.name} · ${tabTitle}`,
        aiScope: p.selected.name,
      })}
    >
      <Tabs
        label="Sistema"
        sub
        items={SYSTEM_SUBS.map((s) => [s, s])}
        value={sub}
        onChange={onSubTab}
      />
      {sub === 'Recursos' ? (
        <ConcentratorResourceSections read={concentratorReader(p)} />
      ) : (
        <ConcSubRead
          p={p}
          title={sub}
          view={concSystemViews[sub]}
          openAccess={openAccess}
        />
      )}
    </TabNavContext.Provider>
  );
}

export function ConcentratorMonitoringTab({
  p,
  subTab,
  onSubTab,
}: {
  p: Props;
  subTab?: string;
  onSubTab?: (next: string) => void;
}) {
  return (
    <DeviceMonitoring
      profile={p.profile}
      activation={p.activation}
      device={p.selected}
      subTab={subTab}
      onSubTab={onSubTab}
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
  const focus = useContext(EventLogContext);
  return (
    <TabNavContext.Provider
      value={(tabId, tabTitle) => ({
        title: `${p.selected.name} › Log › ${tabTitle}`,
        route: deviceRoute(p.selected.id, 'Log', tabId),
        label: `${p.selected.name} · ${tabTitle}`,
        aiScope: p.selected.name,
      })}
    >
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
        <EquipmentLogContent
          device={p.selected}
          profile={p.profile}
          activation={p.activation}
          connected={p.connected}
          focus={focus}
        />
      )}
    </TabNavContext.Provider>
  );
}

function EquipmentLogContent(
  p: Parameters<typeof DeviceLogTab>[0] & {
    focus?: React.ContextType<typeof EventLogContext>;
  },
) {
  if (p.focus?.deviceId === p.device.id) {
    return (
      <EventDetailPage
        target={p.focus}
        profile={p.profile}
        activation={p.activation}
        connected={p.connected}
        embeddedLog
      />
    );
  }
  return <DeviceLogTab {...p} />;
}
