import { useState } from 'react';
import { DeviceAvailability } from '../monitoring/device-availability';
import { MonitoringAIBar } from '../monitoring/monitoring-ai-bar';
import { MonitoringHealthTab } from '../monitoring/monitoring-health-tab';
import { MonitoringInterfacesTab } from '../monitoring/monitoring-interfaces-tab';
import { MonitoringLogAnalysisTab } from '../monitoring/monitoring-log-analysis-tab';
import { MonitoringSeriesCard } from '../monitoring/monitoring-series-card';
import type { ActiveChartRange } from '../monitoring/monitoring-series-format';
import { Tabs } from '../../shared/ui/Tabs';
import {
  deviceRoute,
  TabNavContext,
  useWorkspace,
} from '../../shared/workspace-context';
import type { Device } from '../equipment/equipment-api';
import { MonitoringScopeCard } from './device-monitoring-card';

export { DeviceOperationalTables } from '../monitoring/device-operational';

const CONC_MON_SUBS = [
  'Sessões',
  'Tráfego',
  'Interfaces',
  'Disponibilidade',
  'Clientes que mais caem',
  'Saúde',
  'Análise de log',
] as const;

type ConcMonSub = (typeof CONC_MON_SUBS)[number];

const MON_EXTRA_SCOPES = [
  ['flapping', 'Oscilação'],
  ['versions', 'Versões'],
  ['hygiene', 'Higiene de secrets'],
  ['duplicates', 'Entre concentradores'],
] as const;

function resolveConcMonSub(value?: string): ConcMonSub {
  return (CONC_MON_SUBS as readonly string[]).includes(value || '')
    ? (value as ConcMonSub)
    : CONC_MON_SUBS[0];
}

function MonitoringSubBody({
  sub,
  profile,
  activation,
  device,
  onActiveRange,
}: {
  sub: ConcMonSub;
  profile: string;
  activation: string;
  device: Device;
  onActiveRange: (range: ActiveChartRange) => void;
}) {
  if (sub === 'Sessões') {
    return (
      <MonitoringSeriesCard
        profile={profile}
        activation={activation}
        deviceId={device.id}
        deviceRevision={device.revision}
        kind="sessions"
        title="Sessões online"
        onActiveRange={onActiveRange}
      />
    );
  }
  if (sub === 'Tráfego') {
    return (
      <MonitoringSeriesCard
        profile={profile}
        activation={activation}
        deviceId={device.id}
        deviceRevision={device.revision}
        kind="traffic"
        title="Tráfego do uplink"
        onActiveRange={onActiveRange}
      />
    );
  }
  if (sub === 'Interfaces') {
    return (
      <MonitoringInterfacesTab
        profile={profile}
        activation={activation}
        deviceId={device.id}
        deviceRevision={device.revision}
        onActiveRange={onActiveRange}
      />
    );
  }
  if (sub === 'Disponibilidade') {
    return (
      <DeviceAvailability
        profile={profile}
        activation={activation}
        device={device}
        onActiveRange={onActiveRange}
      />
    );
  }
  if (sub === 'Saúde') {
    return (
      <MonitoringHealthTab
        profile={profile}
        activation={activation}
        deviceId={device.id}
        onActiveRange={onActiveRange}
      />
    );
  }
  if (sub === 'Análise de log') {
    return (
      <MonitoringLogAnalysisTab
        profile={profile}
        activation={activation}
        deviceId={device.id}
      />
    );
  }
  return (
    <div className="grid monitoring-grid">
      {MON_EXTRA_SCOPES.map(([scope, title]) => (
        <MonitoringScopeCard
          key={scope}
          profile={profile}
          activation={activation}
          device={device}
          scope={scope}
          title={title}
          refresh={0}
        />
      ))}
    </div>
  );
}

function DeviceMonitoringContent({
  profile,
  activation,
  device,
  subTab,
  onSubTab,
}: {
  profile: string;
  activation: string;
  device: Device;
  subTab?: string;
  onSubTab?: (next: string) => void;
}) {
  const [localSub, setLocalSub] = useState<string>(CONC_MON_SUBS[0]);
  const [activeRange, setActiveRange] = useState<ActiveChartRange>({
    title: 'Sessões online',
    window: '24h',
  });
  const ws = useWorkspace();
  const sub = resolveConcMonSub(onSubTab ? subTab : localSub);
  const setSub = onSubTab ?? setLocalSub;
  return (
    <section aria-label="Monitoramento operacional">
      <MonitoringAIBar
        profile={profile}
        activation={activation}
        deviceName={device.name}
        activeRange={activeRange}
        onOpenAISettings={
          ws?.openRoute ? () => ws.openRoute?.('config/ia') : undefined
        }
        onOpenAIHistory={
          ws?.openRoute
            ? () => ws.openRoute?.('ia/' + encodeURIComponent(device.name))
            : undefined
        }
      />
      <TabNavContext.Provider
        value={(tabId, tabTitle) => ({
          title: `${device.name} › Monitoramento › ${tabTitle}`,
          route: deviceRoute(device.id, 'Monitoramento', tabId),
          label: `${device.name} · ${tabTitle}`,
          aiScope: device.name,
        })}
      >
        <Tabs
          label="Monitoramento"
          sub
          items={CONC_MON_SUBS.map((s) => [s, s])}
          value={sub}
          onChange={setSub}
        />
      </TabNavContext.Provider>
      <MonitoringSubBody
        sub={sub}
        profile={profile}
        activation={activation}
        device={device}
        onActiveRange={setActiveRange}
      />
      <p className="muted">
        Tudo aqui atualiza sozinho. Eventos deste equipamento: Log › Histórico.
        Botão direito numa sub-aba: abrir em nova aba ou janela.
      </p>
    </section>
  );
}

/**
 * Displays operational monitoring sub-tabs for a concentrator device.
 */
export function DeviceMonitoring({
  profile,
  activation,
  device,
  subTab,
  onSubTab,
}: {
  profile: string;
  activation: string;
  device: Device;
  subTab?: string;
  onSubTab?: (next: string) => void;
}) {
  const monKey = [profile, activation, device.id, device.revision].join('|');
  return (
    <DeviceMonitoringContent
      key={monKey}
      profile={profile}
      activation={activation}
      device={device}
      subTab={subTab}
      onSubTab={onSubTab}
    />
  );
}
