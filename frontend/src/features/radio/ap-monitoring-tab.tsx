import { useState, type ReactNode } from 'react';
import type { RadioClient, RadioReading } from '../equipment/radio-api';
import { formatMetric } from '../equipment/network-format';
import { readingAge } from '../equipment/equipment-reading-format';
import { useDisplayNow } from '../equipment/equipment-snapshot';
import { DeviceAvailability } from '../monitoring/device-availability';
import { MonitoringAIBar } from '../monitoring/monitoring-ai-bar';
import { MonitoringAPCapacityTab } from '../monitoring/monitoring-ap-capacity-tab';
import { MonitoringHealthTab } from '../monitoring/monitoring-health-tab';
import { MonitoringLogAnalysisTab } from '../monitoring/monitoring-log-analysis-tab';
import { MonitoringSeriesCard } from '../monitoring/monitoring-series-card';
import type { ActiveChartRange } from '../monitoring/monitoring-series-format';
import { DataBlock } from '../../shared/ui/DataBlock';
import { DataTable } from '../../shared/ui/DataTable';
import { DeviceLink, SessionLink } from '../../shared/ui/ResourceLink';
import { Tabs } from '../../shared/ui/Tabs';
import {
  deviceRoute,
  TabNavContext,
  useWorkspace,
} from '../../shared/workspace-context';
import type { RadioEquipmentState } from './radio-equipment-state';
import {
  primaryRadioInterface,
  radioClientName,
  radioMetric,
  radioRatePair,
} from './radio-table-format';

const AP_MONITORING_SUBS = [
  'Clientes conectados',
  'Sinal e ruído',
  'Tráfego',
  'Disponibilidade',
  'Clientes com pior enlace',
  'Saúde',
  'Análise de log',
  'Capacidade',
] as const;

type APMonSub = (typeof AP_MONITORING_SUBS)[number];

function resolveAPSub(value?: string): APMonSub {
  return (AP_MONITORING_SUBS as readonly string[]).includes(value || '')
    ? (value as APMonSub)
    : AP_MONITORING_SUBS[0];
}

function numericMetric(client: RadioClient, name: string, fallback = '') {
  const m =
    radioMetric(client.metrics, name) || radioMetric(client.metrics, fallback);
  return m ? m.value : undefined;
}

function WorstLinkLoginCell({
  client,
  state,
}: {
  client: RadioClient;
  state: RadioEquipmentState;
}) {
  const name = radioClientName(client);
  if (!client.login) return <>{name}</>;
  const openSession = () => {
    if (!client.session || !state.openSession) return;
    state.openSession({
      deviceID: client.session.concentrator_id,
      observation: client.session.observation_id,
      row: '',
      login: client.login,
      originDevice: state.device.id,
    });
  };
  return (
    <SessionLink
      session={{
        login: client.login,
        ip: client.last_ip || client.session?.address || '',
        concentratorId: client.session?.concentrator_id || '',
        observationId: client.session?.observation_id || '',
        cpeId: client.cpe_id || undefined,
        online: Boolean(client.session),
      }}
      onOpen={openSession}
    />
  );
}

function WorstLinkRow({
  client,
  state,
}: {
  client: RadioClient;
  state: RadioEquipmentState;
}) {
  const sig = radioMetric(client.metrics, 'signal');
  const ccq =
    radioMetric(client.metrics, 'ccq') || radioMetric(client.metrics, 'ccq_tx');
  const cpe = client.cpe_id
    ? state.devices?.find((d) => d.id === client.cpe_id)
    : undefined;
  const bad = sig !== undefined && sig.value <= -70;
  return (
    <tr>
      <td>
        <WorstLinkLoginCell client={client} state={state} />
      </td>
      <td>
        {sig ? (
          <span className={bad ? 'st-off' : undefined}>
            {formatMetric(sig.value, sig.unit || 'dBm')}
          </span>
        ) : (
          '—'
        )}
      </td>
      <td>{ccq ? formatMetric(ccq.value, ccq.unit || '%') : '—'}</td>
      <td>{radioRatePair(client.metrics)}</td>
      <td>
        {client.cpe_id ? (
          <DeviceLink
            id={client.cpe_id}
            name={cpe?.name || client.cpe_id}
            onOpen={state.openEquipment}
          />
        ) : (
          <span className="muted">Sem vínculo</span>
        )}
      </td>
    </tr>
  );
}

function APWorstLinksCard({
  state,
  reading,
  age,
}: {
  state: RadioEquipmentState;
  reading?: RadioReading;
  age: string;
}) {
  if (!reading) {
    return (
      <DataBlock
        title="Clientes com pior enlace"
        source="coleta local"
        data={{
          state: 'empty',
          message:
            'Nenhuma leitura salva deste AP. Clique em Atualizar para ler.',
        }}
      />
    );
  }
  const sorted = [...(reading.clients || [])].sort((a, b) => {
    const sa = numericMetric(a, 'signal') ?? 0;
    const sb = numericMetric(b, 'signal') ?? 0;
    return sa - sb;
  });
  return (
    <DataBlock
      title="Clientes com pior enlace"
      source="coleta local"
      age={age}
      data={{
        state: sorted.length ? 'ready' : 'empty',
        message: 'Nenhum cliente conectado na última leitura.',
        content: (
          <DataTable tableId="ap-mon-worst-links">
            <thead>
              <tr>
                <th>Login</th>
                <th>Sinal</th>
                <th>CCQ</th>
                <th>Taxa (TX/RX)</th>
                <th>CPE</th>
              </tr>
            </thead>
            <tbody>
              {sorted.map((c) => (
                <WorstLinkRow
                  key={c.mac + '|' + c.interface}
                  client={c}
                  state={state}
                />
              ))}
            </tbody>
          </DataTable>
        ),
      }}
    />
  );
}

/**
 * Renders AP › Monitoramento with the five sub-tabs using stored radio readings and events.
 */
function APMonitoringBody({
  sub,
  state,
  interfaces,
  age,
  wlanName,
  onActiveRange,
}: {
  sub: APMonSub;
  state: RadioEquipmentState;
  interfaces: ReactNode;
  age: string;
  wlanName: string;
  onActiveRange: (range: ActiveChartRange) => void;
}) {
  if (sub === 'Clientes conectados') {
    return (
      <MonitoringSeriesCard
        profile={state.profile}
        activation={state.activation}
        deviceId={state.device.id}
        deviceRevision={state.device.revision}
        kind="ap_clients"
        title="Clientes conectados"
        onActiveRange={onActiveRange}
      />
    );
  }
  if (sub === 'Sinal e ruído') {
    return (
      <MonitoringSeriesCard
        profile={state.profile}
        activation={state.activation}
        deviceId={state.device.id}
        deviceRevision={state.device.revision}
        kind="ap_signal"
        title="Sinal médio e ruído"
        onActiveRange={onActiveRange}
      />
    );
  }
  if (sub === 'Tráfego') {
    return (
      <div>
        <MonitoringSeriesCard
          profile={state.profile}
          activation={state.activation}
          deviceId={state.device.id}
          deviceRevision={state.device.revision}
          kind="ap_traffic"
          title={`Tráfego da ${wlanName}`}
          onActiveRange={onActiveRange}
        />
        <div className="sp10" />
        {interfaces}
      </div>
    );
  }
  if (sub === 'Disponibilidade') {
    return (
      <DeviceAvailability
        profile={state.profile}
        activation={state.activation}
        device={state.device}
        onActiveRange={onActiveRange}
      />
    );
  }
  if (sub === 'Clientes com pior enlace')
    return <APWorstLinksCard state={state} reading={state.reading} age={age} />;
  if (sub === 'Saúde')
    return (
      <MonitoringHealthTab
        profile={state.profile}
        activation={state.activation}
        deviceId={state.device.id}
        onActiveRange={onActiveRange}
      />
    );
  if (sub === 'Análise de log')
    return (
      <MonitoringLogAnalysisTab
        profile={state.profile}
        activation={state.activation}
        deviceId={state.device.id}
        isAP
      />
    );
  return (
    <MonitoringAPCapacityTab
      profile={state.profile}
      activation={state.activation}
      deviceId={state.device.id}
      onActiveRange={onActiveRange}
    />
  );
}

export function APMonitoringTab({
  state,
  interfaces,
  subTab,
  onSubTab,
}: {
  state: RadioEquipmentState;
  interfaces: ReactNode;
  subTab?: string;
  onSubTab?: (next: string) => void;
}) {
  const [localSub, setLocalSub] = useState<string>(AP_MONITORING_SUBS[0]);
  const [activeRange, setActiveRange] = useState<ActiveChartRange>({
    title: 'Clientes conectados',
    window: '24h',
  });
  const ws = useWorkspace();
  const sub = resolveAPSub(onSubTab ? subTab : localSub);
  const setSub = onSubTab ?? setLocalSub;
  const now = useDisplayNow();
  const reading = state.reading;
  const at = reading?.registration_at ?? reading?.observed_at;
  const age = reading ? readingAge(at, now) : '';
  const wlanName =
    primaryRadioInterface(reading?.interfaces || [])?.name || 'wlan1';
  return (
    <TabNavContext.Provider
      value={(tabId, tabTitle) => ({
        title: `${state.device.name} › Monitoramento › ${tabTitle}`,
        route: deviceRoute(state.device.id, 'Monitoramento', tabId),
        label: `${state.device.name} · ${tabTitle}`,
        aiScope: state.device.name,
      })}
    >
      <MonitoringAIBar
        profile={state.profile}
        activation={state.activation}
        deviceName={state.device.name}
        activeRange={activeRange}
        onOpenAISettings={
          ws?.openRoute ? () => ws.openRoute?.('config/ia') : undefined
        }
        onOpenAIHistory={
          ws?.openRoute
            ? () =>
                ws.openRoute?.('ia/' + encodeURIComponent(state.device.name))
            : undefined
        }
      />
      <Tabs
        label="Monitoramento do AP"
        sub
        items={AP_MONITORING_SUBS.map((s) => [s, s])}
        value={sub}
        onChange={setSub}
      />
      <APMonitoringBody
        sub={sub}
        state={state}
        interfaces={interfaces}
        age={age}
        wlanName={wlanName}
        onActiveRange={setActiveRange}
      />
      <p className="muted">
        Tudo aqui atualiza sozinho. Eventos deste equipamento: Log › Histórico.
        Botão direito numa sub-aba: abrir em nova aba ou janela.
      </p>
    </TabNavContext.Provider>
  );
}
