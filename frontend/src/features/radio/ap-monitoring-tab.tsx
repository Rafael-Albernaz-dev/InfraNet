import { useState, type ReactNode } from 'react';
import type { RadioClient, RadioReading } from '../equipment/radio-api';
import { formatMetric, formatVolume } from '../equipment/network-format';
import { readingAge } from '../equipment/equipment-reading-format';
import { useDisplayNow } from '../equipment/equipment-snapshot';
import { DeviceAvailability } from '../monitoring/device-availability';
import { DataBlock } from '../../shared/ui/DataBlock';
import { DataTable } from '../../shared/ui/DataTable';
import { KeyValues } from '../../shared/ui/KeyValues';
import { DeviceLink, SessionLink } from '../../shared/ui/ResourceLink';
import { Tabs } from '../../shared/ui/Tabs';
import { deviceRoute, TabNavContext } from '../../shared/workspace-context';
import type { RadioEquipmentState } from './radio-equipment-state';
import {
  averageRadioClientMetric,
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

function signalDistribution(clients: RadioClient[]): [string, string][] {
  let good = 0;
  let mid = 0;
  let bad = 0;
  for (const c of clients) {
    const sig = numericMetric(c, 'signal');
    if (sig === undefined) continue;
    if (sig > -60) good++;
    else if (sig >= -70) mid++;
    else bad++;
  }
  return [
    ['melhor que −60 dBm', String(good)],
    ['−60 a −70 dBm', String(mid)],
    ['pior que −70 dBm', String(bad)],
  ];
}

function worstSignalLabel(clients: RadioClient[]): string {
  let worst: { name: string; value: number; unit?: string } | undefined;
  for (const c of clients) {
    const m = radioMetric(c.metrics, 'signal');
    if (!m) continue;
    if (!worst || m.value < worst.value) {
      worst = { name: radioClientName(c), value: m.value, unit: m.unit };
    }
  }
  return worst
    ? `${formatMetric(worst.value, worst.unit || 'dBm')} · ${worst.name}`
    : 'Não informado nesta leitura';
}

function APConnectedSummary({
  reading,
  age,
}: {
  reading?: RadioReading;
  age: string;
}) {
  if (!reading) {
    return (
      <DataBlock
        title="Clientes conectados"
        source="coleta local"
        data={{
          state: 'empty',
          message:
            'Nenhuma leitura salva deste AP. Clique em Atualizar para ler.',
        }}
      />
    );
  }
  const clients = reading.clients || [];
  const linked = clients.filter((c) => Boolean(c.cpe_id)).length;
  const ssid = primaryRadioInterface(reading.interfaces)?.ssid || '—';
  return (
    <DataBlock
      title="Clientes conectados"
      source="coleta local"
      age={age}
      data={{
        state: 'ready',
        content: (
          <>
            <KeyValues
              rows={[
                ['Clientes agora', String(clients.length)],
                ['Com CPE vinculada', String(linked)],
                ['Sem vínculo', String(clients.length - linked)],
                ['SSID principal', ssid],
              ]}
            />
            <p className="muted">
              Série histórica contínua de clientes do AP ainda não é salva pelo
              coletor; exibindo a leitura mais recente.
            </p>
          </>
        ),
      }}
    />
  );
}

function APSignalNoiseCard({
  reading,
  age,
}: {
  reading?: RadioReading;
  age: string;
}) {
  if (!reading) {
    return (
      <DataBlock
        title="Sinal médio e ruído"
        source="coleta local"
        data={{
          state: 'empty',
          message:
            'Nenhuma leitura salva deste AP. Clique em Atualizar para ler.',
        }}
      />
    );
  }
  const clients = reading.clients || [];
  const iface = primaryRadioInterface(reading.interfaces);
  const noise = iface && radioMetric(iface.metrics, 'noise');
  const dist = signalDistribution(clients);
  return (
    <div className="grid">
      <DataBlock
        title="Sinal médio e ruído"
        source="coleta local"
        age={age}
        data={{
          state: 'ready',
          content: (
            <KeyValues
              rows={[
                [
                  'Sinal médio',
                  averageRadioClientMetric(clients, 'signal') ||
                    'Não informado nesta leitura',
                ],
                [
                  'Ruído',
                  noise
                    ? formatMetric(noise.value, noise.unit)
                    : 'Não informado nesta leitura',
                ],
                [
                  'CCQ médio (TX)',
                  averageRadioClientMetric(clients, 'ccq', 'ccq_tx') ||
                    'Não informado nesta leitura',
                ],
                ['Pior sinal', worstSignalLabel(clients)],
              ]}
            />
          ),
        }}
      />
      <DataBlock
        title="Distribuição do sinal"
        source="coleta local"
        age={age}
        data={{
          state: 'ready',
          content: (
            <DataTable tableId="ap-mon-signal-dist">
              <thead>
                <tr>
                  <th>Faixa</th>
                  <th>Clientes</th>
                </tr>
              </thead>
              <tbody>
                {dist.map(([label, count]) => (
                  <tr key={label}>
                    <td>{label}</td>
                    <td>
                      {label === 'pior que −70 dBm' && Number(count) > 0 ? (
                        <span className="st-off">{count}</span>
                      ) : (
                        count
                      )}
                    </td>
                  </tr>
                ))}
              </tbody>
            </DataTable>
          ),
        }}
      />
    </div>
  );
}

function APTrafficCard({
  reading,
  interfaces,
  age,
}: {
  reading?: RadioReading;
  interfaces: ReactNode;
  age: string;
}) {
  if (!reading) {
    return (
      <DataBlock
        title="Tráfego"
        source="coleta local"
        data={{
          state: 'empty',
          message:
            'Nenhuma leitura salva deste AP. Clique em Atualizar para ler.',
        }}
      />
    );
  }
  let totalTx = 0;
  let totalRx = 0;
  let hasBytes = false;
  for (const c of reading.clients || []) {
    const tx = radioMetric(c.metrics, 'bytes_tx')?.value;
    const rx = radioMetric(c.metrics, 'bytes_rx')?.value;
    if (tx !== undefined) {
      totalTx += tx;
      hasBytes = true;
    }
    if (rx !== undefined) {
      totalRx += rx;
      hasBytes = true;
    }
  }
  return (
    <div className="grid">
      <DataBlock
        title="Tráfego dos clientes (acumulado na leitura)"
        source="coleta local"
        age={age}
        data={{
          state: 'ready',
          content: (
            <>
              <KeyValues
                rows={[
                  ['TX acumulado', hasBytes ? formatVolume(totalTx) : '—'],
                  ['RX acumulado', hasBytes ? formatVolume(totalRx) : '—'],
                ]}
              />
              <p className="muted">
                Série temporal de tráfego por segundo da interface sem fio ainda
                não é armazenada pelo coletor.
              </p>
            </>
          ),
        }}
      />
      {interfaces}
    </div>
  );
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
  const sub = resolveAPSub(onSubTab ? subTab : localSub);
  const setSub = onSubTab ?? setLocalSub;
  const now = useDisplayNow();
  const reading = state.reading;
  const at = reading?.registration_at ?? reading?.observed_at;
  const age = reading ? readingAge(at, now) : '';
  return (
    <TabNavContext.Provider
      value={(tabId, tabTitle) => ({
        title: `${state.device.name} › Monitoramento › ${tabTitle}`,
        route: deviceRoute(state.device.id, 'Monitoramento', tabId),
        label: `${state.device.name} · ${tabTitle}`,
        aiScope: state.device.name,
      })}
    >
      <Tabs
        label="Monitoramento do AP"
        sub
        items={AP_MONITORING_SUBS.map((s) => [s, s])}
        value={sub}
        onChange={setSub}
      />
      {sub === 'Clientes conectados' && (
        <APConnectedSummary reading={reading} age={age} />
      )}
      {sub === 'Sinal e ruído' && (
        <APSignalNoiseCard reading={reading} age={age} />
      )}
      {sub === 'Tráfego' && (
        <APTrafficCard reading={reading} interfaces={interfaces} age={age} />
      )}
      {sub === 'Disponibilidade' && (
        <DeviceAvailability
          profile={state.profile}
          activation={state.activation}
          device={state.device}
        />
      )}
      {sub === 'Clientes com pior enlace' && (
        <APWorstLinksCard state={state} reading={reading} age={age} />
      )}
      <p className="muted">
        Eventos deste equipamento: Log › Histórico. Botão direito numa sub-aba:
        abrir em nova aba ou janela.
      </p>
    </TabNavContext.Provider>
  );
}
