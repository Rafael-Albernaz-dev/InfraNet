import type { PPReadResult } from '../../platform/wails/presentation';
import {
  formatRouterDuration,
  formatRouterSize,
} from '../../features/equipment/network-format';
import { ConcentratorRead } from '../../features/pppoe/pppoe-diag-concentrator-read';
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
  ConcentratorResources,
  ConcentratorUsers,
} from '../../features/concentrator/concentrator-system';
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

const concIPViews = {
  Endereços: ['conc-addresses', ConcentratorAddresses],
  Pools: ['conc-pools', ConcentratorPools],
  Rotas: ['conc-routes', ConcentratorRoutes],
  DNS: ['conc-dns', ConcentratorDNS],
  Serviços: ['conc-services', ConcentratorServices],
} as const;

function ConcentratorResourceView({ result }: { result: PPReadResult }) {
  return (
    <ConcentratorResources
      result={result}
      format={{
        uptime: (raw) => formatRouterDuration(raw, 'clock'),
        size: formatRouterSize,
      }}
    />
  );
}

const concSystemViews = {
  Recursos: ['conc-resources', ConcentratorResourceView],
  Saúde: ['conc-health', ConcentratorHealth],
  'RouterBOARD e pacotes': ['conc-board', ConcentratorBoard],
  'Relógio e NTP': ['conc-clock', ConcentratorClock],
  Usuários: ['conc-users', ConcentratorUsers],
} as const;

type SheetSubProps = {
  p: Props;
  subTab: string;
  onSubTab: (next: string) => void;
};

export function ConcentratorIPTab({ p, subTab, onSubTab }: SheetSubProps) {
  const sub = resolveSub(IP_SUBS, subTab);
  return (
    <>
      <Tabs
        label="IP"
        sub
        items={IP_SUBS.map((s) => [s, s])}
        value={sub}
        onChange={onSubTab}
      />
      {renderIPSub(p, sub)}
    </>
  );
}

function renderIPSub(p: Props, sub: (typeof IP_SUBS)[number]) {
  if (sub !== 'DHCP' && p.selected.role === 'concentrator')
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
  return unbuiltConcBlock(sub);
}

function ConcSubRead({
  p,
  title,
  view,
}: {
  p: Props;
  title: string;
  view:
    | (typeof concIPViews)[keyof typeof concIPViews]
    | (typeof concSystemViews)[keyof typeof concSystemViews];
}) {
  const [scope, View] = view;
  return (
    <ConcentratorRead
      profile={p.profile}
      activation={p.activation}
      device={p.selected}
      scope={scope}
      secondary={scope === 'conc-users' ? 'conc-users-live' : undefined}
      title={title}
      blocked={!p.connected || equipmentReadBlocked(p)}
    >
      {(result, live, stale) => (
        <View result={result} live={live} stale={stale} />
      )}
    </ConcentratorRead>
  );
}

export function ConcentratorFirewallTab() {
  return unbuiltConcBlock('Firewall');
}

export function ConcentratorSistemaTab({ p, subTab, onSubTab }: SheetSubProps) {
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
      {p.selected.role === 'concentrator' ? (
        <ConcSubRead p={p} title={sub} view={concSystemViews[sub]} />
      ) : (
        unbuiltConcBlock(sub)
      )}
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
