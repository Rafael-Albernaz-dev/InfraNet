import { APClientBindBlock } from './ap-client-bind-block';
import type { RadioClient } from '../equipment/radio-api';
import { useEffect, useState } from 'react';
import { equipmentAPI, type Device } from '../equipment/equipment-api';
import { Tabs } from '../../shared/ui/Tabs';
import { DataBlock } from '../../shared/ui/DataBlock';
import { KeyValues } from '../../shared/ui/KeyValues';
import { Button } from '../../shared/ui/Button';
import { formatMetric, formatVolume } from '../equipment/network-format';
import { formatPPUptime } from '../equipment/pppoe-format';
import type { RadioEquipmentState } from './radio-equipment-state';
import { SessionHistory } from '../pppoe/session-history';
import { PPPoEReadPanel } from '../pppoe/pppoe-diagnostics';
import { SessionPing } from '../pppoe/session-ping';
import { BindCPE } from './cpe-bind-dialog';
import { cpeBindTarget } from './cpe-bind-target';
import { APClientSession, APClientTrafficSummary } from './ap-client-pppoe';
import { useAPClientSession } from './use-ap-client-session';
import { useOwnerDocument } from '../../shared/hooks/use-owner-document';
import {
  radioClientName,
  radioMetric,
  radioRatePair,
  radioSignalPair,
} from './radio-table-format';

const missing = 'Não informado nesta leitura';
const tabs = [
  ['resumo', 'Resumo'],
  ['sinal', 'Sinal'],
  ['trafego', 'Tráfego'],
  ['historico', 'Histórico'],
] as const;
type Tab = (typeof tabs)[number][0];
export type ClientContext = Pick<
  RadioEquipmentState,
  'device' | 'profile' | 'activation' | 'openSession' | 'openEquipment'
> & { interfaceSSID?: string };
export type APClientView = ClientContext & { client: RadioClient };

function observedMetric(client: RadioClient, key: string) {
  const value = radioMetric(client.metrics, key);
  return value ? formatMetric(value.value, value.unit) : missing;
}

export function RadioAPClient({
  client,
  state,
  back,
}: {
  client: RadioClient;
  state: ClientContext;
  back: () => void;
}) {
  const [tab, setTab] = useState<Tab>('resumo');
  const concentrator = useClientConcentrator(state, client.session);
  return (
    <section aria-label="Cliente no AP">
      <APClientHeader
        client={client}
        state={state}
        back={back}
        concentrator={concentrator}
      />
      <Tabs items={tabs} value={tab} onChange={setTab} label="Cliente no AP" />
      <APClientTab
        tab={tab}
        client={client}
        state={state}
        concentrator={concentrator}
        setTab={setTab}
      />
    </section>
  );
}

function APClientHeader({
  client,
  state,
  back,
  concentrator,
}: Omit<TabProps, 'tab'> & { back: () => void }) {
  const signal = radioSignalPair(client.metrics);
  return (
    <>
      <div className="head">
        <div className="grow">
          <h1>
            {client.login || radioClientName(client)}
            {client.login && client.session?.client && (
              <span className="detail-client-name">
                {' '}
                · {client.session.client}
              </span>
            )}
          </h1>
          <div className="meta">
            Cliente no AP · {state.device.name} ·{' '}
            <span className="st-on">ONLINE</span> · Sinal (TX/RX){' '}
            <span title={signal.reason}>{signal.text}</span>
            {client.wireless_uptime &&
              ` · no AP há ${formatPPUptime(client.wireless_uptime)}`}{' '}
            · {client.cpe_id ? 'CPE vinculada' : 'sem CPE vinculada'}
          </div>
        </div>
        <Button onClick={back}>Voltar</Button>
        <ClientBind client={client} state={state} />
      </div>
      {!client.cpe_id && (
        <p className="note">
          Sem CPE vinculada: você vê o que o <strong>AP</strong> e o{' '}
          <strong>concentrador</strong> sabem deste cliente. Para abrir a antena
          por dentro (rádio, rede, serviços, configuração), vincule a CPE: o app
          já sabe o AP e o MAC, falta só entrar nela.
        </p>
      )}
      <div className="chain">
        Cadeia:{' '}
        {concentrator && (
          <>
            <ClientEquipmentLink
              id={concentrator.id}
              name={'Concentrador: ' + concentrator.name}
              state={state}
            />{' '}
            ›{' '}
          </>
        )}
        <ClientEquipmentLink
          id={state.device.id}
          name={'AP: ' + state.device.name}
          state={state}
        />
        {' › '}
        <span className="elo cur" aria-current="page">
          ● Login: {client.login || 'Login não achado'}
        </span>
        {' › '}
        <span className="elo off">
          CPE: {client.cpe_id ? 'vinculada' : 'sem vínculo'}
        </span>
      </div>
    </>
  );
}

function ClientEquipmentLink({
  id,
  name,
  state,
}: {
  id: string;
  name: string;
  state: ClientContext;
}) {
  return (
    <a
      className="elo"
      href={'#ficha/' + encodeURIComponent(id)}
      onClick={(event) => {
        event.preventDefault();
        state.openEquipment?.(id);
      }}
    >
      {name}
    </a>
  );
}

function ClientBind({ client, state }: Pick<TabProps, 'client' | 'state'>) {
  const target = client.cpe_id
    ? undefined
    : cpeBindTarget(client, state.device.id, state.device.name);
  return (
    <BindCPE
      profile={state.profile}
      activation={state.activation}
      label="Vincular a CPE"
      target={target}
      openEquipment={state.openEquipment}
    />
  );
}

function useClientConcentrator(
  state: ClientContext,
  session?: RadioClient['session'],
) {
  const [device, setDevice] = useState<Device>();
  const id = session?.concentrator_id;
  const { profile, activation } = state;
  useEffect(() => {
    if (!id) return;
    let alive = true;
    void equipmentAPI
      .get(profile, activation, id)
      .then((result) => {
        if (
          alive &&
          result.code === 'OK' &&
          result.profile_id === profile &&
          result.activation_id === activation &&
          result.data?.device?.id === id
        ) {
          setDevice(result.data.device);
        }
      })
      .catch(() => {});
    return () => {
      alive = false;
    };
  }, [profile, activation, id]);
  return device?.id === id ? device : undefined;
}

type TabProps = {
  tab: Tab;
  client: RadioClient;
  state: ClientContext;
  concentrator?: Device;
  setTab?: (tab: Tab) => void;
};

function APClientTab(p: TabProps) {
  const { tab, client, state, concentrator } = p;
  if (tab === 'historico') {
    return concentrator && client.login ? (
      <SessionHistory
        profile={state.profile}
        activation={state.activation}
        device={concentrator}
        login={client.login}
      />
    ) : (
      <DataBlock
        title="Histórico"
        source="Cadastro local"
        data={{ state: 'empty', message: 'Sem sessão PPPoE vinculada' }}
      />
    );
  }
  if (tab === 'trafego') return <APClientTraffic {...p} />;
  if (tab === 'sinal') {
    const signal = radioSignalPair(client.metrics);
    return (
      <DataBlock
        title="Sinal (TX/RX)"
        source={state.device.name}
        data={{
          state: 'ready',
          content: (
            <KeyValues
              rows={[
                [
                  'Sinal na CPE (TX)',
                  <span title={signal.txReason}>{signal.txText}</span>,
                ],
                [
                  'Sinal no AP (RX)',
                  <span title={signal.rxReason}>{signal.rxText}</span>,
                ],
              ]}
            />
          ),
        }}
      />
    );
  }
  return <APClientOverview {...p} showTraffic={() => p.setTab?.('trafego')} />;
}

function APClientTraffic({ state, client, concentrator }: TabProps) {
  const session = client.session;
  if (session && concentrator) {
    return (
      <PPPoEReadPanel
        profile={state.profile}
        activation={state.activation}
        device={concentrator}
        observation={session.observation_id}
        rows={[session.row_id]}
        traffic
        panel
      />
    );
  }
  const counters = client.counters;
  if (!counters)
    return (
      <DataBlock
        title="Tráfego ao vivo"
        source={state.device.name}
        data={{
          state: 'empty',
          message: 'Contadores indisponíveis nesta leitura',
        }}
      />
    );
  return (
    <DataBlock
      title="Tráfego visto pelo AP"
      source={state.device.name}
      data={{
        state: 'ready',
        content: (
          <KeyValues
            rows={[
              ['Enviados pelo AP', formatVolume(counters.tx_bytes)],
              ['Recebidos pelo AP', formatVolume(counters.rx_bytes)],
            ]}
          />
        ),
      }}
    />
  );
}

function APClientOverview({
  client,
  state,
  concentrator,
  showTraffic,
}: TabProps & { showTraffic: () => void }) {
  const [doc, attach] = useOwnerDocument();
  const detail = useAPClientSession(state, client.session, doc);
  const station: [string, React.ReactNode][] = [
    [
      'Interface',
      [client.interface, state.interfaceSSID].filter(Boolean).join(' · '),
    ],
    ['MAC', client.mac],
    ['Nome do rádio', client.name || missing],
    ['Sinal', observedMetric(client, 'signal')],
    ['Cadeias (0 / 1)', clientChains(client)],
    [
      'Sinal na CPE',
      <>
        {observedMetric(client, 'remote_signal')}
        {radioMetric(client.metrics, 'remote_signal') && (
          <span className="muted"> · informado pelo AP</span>
        )}
      </>,
    ],
    ['SNR', observedMetric(client, 'snr')],
    [
      'CCQ',
      radioMetric(client.metrics, 'ccq_tx')
        ? observedMetric(client, 'ccq_tx')
        : observedMetric(client, 'ccq'),
    ],
    ['Taxas (TX/RX)', radioRatePair(client.metrics)],
    ['Distância', observedMetric(client, 'distance')],
    ['Conectado ao AP há', formatPPUptime(client.wireless_uptime)],
    [
      'Último IP',
      client.last_ip ? (
        <>
          {client.last_ip}
          <span className="muted"> · tabela do AP</span>
        </>
      ) : (
        missing
      ),
    ],
  ];
  return (
    <div className="grid ap-client-grid" ref={attach}>
      <DataBlock
        title="Visto pelo AP"
        source={`SSH (${state.device.name})`}
        age="a cada 5 s"
        data={{ state: 'ready', content: <KeyValues rows={station} /> }}
      />
      <APClientSession
        client={client}
        state={state}
        concentrator={concentrator}
        detail={detail}
      />
      <APClientTrafficSummary
        detail={detail}
        concentrator={concentrator}
        showTraffic={showTraffic}
      />
      <DataBlock
        title="Ações"
        source="AP e concentrador"
        data={{
          state: 'ready',
          content: (
            <APClientActions
              state={state}
              client={client}
              concentrator={concentrator}
            />
          ),
        }}
      />
      <APClientBindBlock client={client} state={state} />
    </div>
  );
}

function APClientActions({
  state,
  client,
  concentrator,
}: Omit<TabProps, 'tab'>) {
  const session = client.session;
  return (
    <>
      <div className="actions">
        {concentrator && session?.address && (
          <SessionPing
            profile={state.profile}
            activation={state.activation}
            device={concentrator}
            observation={session.observation_id}
            row={session.row_id}
            address={session.address}
            blocked={false}
            compact
            triggerLabel="Ping pelo concentrador"
          />
        )}
        {concentrator && session?.address && (
          <SessionPing
            profile={state.profile}
            activation={state.activation}
            device={concentrator}
            observation={session.observation_id}
            row={session.row_id}
            address={session.address}
            blocked={!state.device.active || !state.device.fingerprint}
            pingAP={state.device}
            identity={
              client.login
                ? {
                    login: client.login,
                    caller_id: client.mac,
                    address: session.address,
                  }
                : undefined
            }
            compact
            triggerLabel="Ping pelo AP"
          />
        )}
        <Button disabled>Desconectar do AP</Button>
      </div>
      <p className="muted">
        Como na Registration do WinBox e na lista de estações do airOS.{' '}
        <span className="tag">altera o AP · Grill</span> Desconectar derruba o
        cliente por alguns segundos; a CPE volta sozinha.
      </p>
    </>
  );
}

function clientChains(client: RadioClient) {
  const chains = ['chain0', 'chain1'].map((key) =>
    radioMetric(client.metrics, key),
  );
  if (!chains.some(Boolean)) return missing;
  return chains
    .map((chain) => (chain ? formatMetric(chain.value, chain.unit) : missing))
    .join(' / ');
}
