import { useCallback, useState } from 'react';
import { DeviceAvailability } from '../monitoring/device-availability';
import { DataBlock } from '../../shared/ui/DataBlock';
import { Button } from '../../shared/ui/Button';
import { Tabs } from '../../shared/ui/Tabs';
import { deviceRoute, TabNavContext } from '../../shared/workspace-context';
import type { Device } from '../equipment/equipment-api';
import { MonitoringScopeCard } from './device-monitoring-card';
import { PPPoEReadPanel } from './pppoe-diagnostics';

export { DeviceOperationalTables } from '../monitoring/device-operational';

const CONC_MON_SUBS = [
  'Sessões',
  'Tráfego',
  'Interfaces',
  'Disponibilidade',
  'Clientes que mais caem',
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

function MonitoringTrafficCard() {
  return (
    <DataBlock
      title="Tráfego do uplink"
      source="coleta local"
      data={{
        state: 'empty',
        message:
          'Série histórica de tráfego do uplink ainda não armazenada. Veja o consumo atual das interfaces na sub-aba Interfaces.',
      }}
    />
  );
}

function MonitoringSubBody({
  sub,
  profile,
  activation,
  device,
  refresh,
}: {
  sub: ConcMonSub;
  profile: string;
  activation: string;
  device: Device;
  refresh: number;
}) {
  if (sub === 'Sessões') {
    return (
      <MonitoringScopeCard
        profile={profile}
        activation={activation}
        device={device}
        scope="series"
        title="Curva de sessões"
        refresh={refresh}
      />
    );
  }
  if (sub === 'Tráfego') return <MonitoringTrafficCard />;
  if (sub === 'Interfaces') {
    return (
      <PPPoEReadPanel
        profile={profile}
        activation={activation}
        device={device}
        observation=""
        rows={[]}
        health
        healthView="uplinks"
        blocked={!device.fingerprint || !device.active}
      />
    );
  }
  if (sub === 'Disponibilidade') {
    return (
      <DeviceAvailability
        profile={profile}
        activation={activation}
        device={device}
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
          refresh={refresh}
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
  const [refresh, bump] = useState(0);
  const [localSub, setLocalSub] = useState<string>(CONC_MON_SUBS[0]);
  const completed = useCallback(() => bump((n) => n + 1), []);
  const sub = resolveConcMonSub(onSubTab ? subTab : localSub);
  const setSub = onSubTab ?? setLocalSub;
  return (
    <section aria-label="Monitoramento operacional">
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
      <div className="bar">
        <span className="muted">
          Atualização sob demanda. Ler a série salva não consulta o equipamento.
        </span>
        <span className="grow" />
        <PPPoEReadPanel
          profile={profile}
          activation={activation}
          device={device}
          observation=""
          rows={[]}
          monitoring
          summaryOnly
          actionsOnly
          onRead={completed}
        />
        <Button onClick={completed}>Reabrir série local</Button>
      </div>
      <MonitoringSubBody
        sub={sub}
        profile={profile}
        activation={activation}
        device={device}
        refresh={refresh}
      />
      <p className="muted">
        Eventos deste equipamento: Log › Histórico. Botão direito numa sub-aba:
        abrir em nova aba ou janela.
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
