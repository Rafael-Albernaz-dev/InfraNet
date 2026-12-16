import { APMapNotice, APStationNotice } from './ap-operating-notices';
import { isAPStationMode } from './ap-station-mode';
import { AP_REGISTRATION_INTERVAL_SECONDS } from './automatic-tab-refresh';
import { RadioSummary } from './radio-summary';
import type { ReactNode } from 'react';
import { Fragment } from 'react';
import { readingAge } from '../equipment/equipment-reading-format';
import { useDisplayNow } from '../equipment/equipment-snapshot';
import {
  formatMetric,
  formatRouterDuration,
} from '../equipment/network-format';
import type { RadioReading } from '../equipment/radio-api';
import { RadioFamilies, RadioRoles } from '../equipment/radio-contract';
import { RadioUnsupportedNotice } from './radio-equipment-parts';
import { DeviceLink } from '../../shared/ui/ResourceLink';
import { APMonitoringTab } from './ap-monitoring-tab';
import type { RadioEquipmentState } from './radio-equipment-state';
import { createEquipmentPage } from './radio-equipment-state';
import {
  equipmentRadioError,
  equipmentRadioTechnical,
} from './radio-equipment-status';
import { RadioClients, RadioInterfaces } from './radio-equipment-tables';
import { RadioReadingDetails } from './radio-reading-details';
import {
  averageRadioClientMetric,
  primaryRadioInterface,
  radioMetric,
  radioRatePair,
} from './radio-table-format';
import { Button } from '../../shared/ui/Button';
import type { DataState } from '../../shared/ui/DataBlock';
import { DataBlock } from '../../shared/ui/DataBlock';
import { KeyValues } from '../../shared/ui/KeyValues';

type Ready = RadioEquipmentState & { reading: RadioReading };
type ViewProps = {
  state: Ready;
  tab: string;
  subTab?: string;
  onSubTab?: (next: string) => void;
  retry: () => void;
  limits: React.ReactNode;
  interfaces: React.ReactNode;
  pagination?: React.ReactNode;
};
function apMetric(reading: RadioReading, name: string) {
  if (name === 'noise') {
    const iface = primaryRadioInterface(reading.interfaces);
    const value = iface && radioMetric(iface.metrics, name);
    return value && formatMetric(value.value, value.unit);
  }
  if (name === 'ccq')
    return averageRadioClientMetric(reading.clients, name, 'ccq_tx');
  if (name === 'signal' || name === 'snr')
    return averageRadioClientMetric(reading.clients, name);
  return undefined;
}
function metric(reading: RadioReading, name: string) {
  const value = reading.metrics.find(
    (m) =>
      (m.name === name || (name === 'ccq' && m.name === 'ccq_tx')) &&
      m.quality !== 'unavailable',
  );
  if (value) return formatMetric(value.value, value.unit);
  const apValue =
    reading.perspective === 'AP' ? apMetric(reading, name) : undefined;
  return apValue ?? 'Não informado nesta leitura';
}
function RadioIdentity({ state }: { state: Ready }) {
  const r = state.reading;
  const rows = [
    ['Identidade', r.device_name],
    ['Modelo', r.model],
    ['Firmware', r.version],
    ['Uptime', formatRouterDuration(r.device_uptime)],
    ['CPU', metric(r, 'cpu')],
    ['Tensão', metric(r, 'voltage')],
    ['Temperatura', metric(r, 'temperature')],
  ];
  return (
    <dl className="kv">
      {rows.map(([name, value]) => (
        <Fragment key={name}>
          <dt>{name}</dt>
          <dd>{value || 'Não informado nesta leitura'}</dd>
        </Fragment>
      ))}
    </dl>
  );
}
function RadioMetricsBody({ state, tab }: { state: Ready; tab: string }) {
  const names: [string, string][] = [
    ['cpu', 'CPU'],
    ['voltage', 'Tensão'],
    ['temperature', 'Temperatura'],
    ['signal', 'Sinal'],
    ['snr', 'SNR'],
    ['noise', 'Ruído'],
    ['ccq', 'CCQ'],
  ];
  const rows: [string, ReactNode][] = names
    .filter(
      ([name]) =>
        name !== 'temperature' ||
        state.reading.metrics.some((m) => m.name === name),
    )
    .map(([name, label]) => [label, metric(state.reading, name)]);
  if (tab === 'Enlace') {
    rows.push(['Taxas (TX/RX)', radioRatePair(state.reading.metrics)]);
    const id = state.radio.view?.link?.ap_id,
      ap = state.devices?.find((d) => d.id === id);
    rows.push([
      'AP de origem',
      ap ? (
        <DeviceLink
          id={ap.id}
          name={ap.name}
          device={{
            id: ap.id,
            name: ap.name,
            address: ap.address,
            role: ap.role,
            revision: ap.revision,
            active: ap.active,
            note: ap.note,
            inMaintenance: Boolean(ap.maintenance),
          }}
          onOpen={state.openEquipment}
        />
      ) : (
        'Não informado nesta leitura'
      ),
    ]);
  }
  if (state.reading.family !== RadioFamilies.intelbrasWOM)
    return <KeyValues rows={rows} />;
  return (
    <>
      <p className="muted">— Campo ausente na leitura da WOM</p>
      <KeyValues
        rows={rows.map(([label, value]) => [
          label,
          value === 'Não informado nesta leitura' ? (
            <span title="Campo ausente na leitura da WOM">—</span>
          ) : (
            value
          ),
        ])}
      />
    </>
  );
}
function RadioReopen({ state }: { state: Ready }) {
  const page = createEquipmentPage(state);
  return (
    <Button onClick={() => void page(0, true)}>Reabrir rádio armazenado</Button>
  );
}
function RadioEquipmentBody({
  state,
  tab,
  pagination,
}: Omit<ViewProps, 'retry'>) {
  const now = useDisplayNow();
  if (
    state.reading.family === RadioFamilies.unsupported &&
    state.device.role !== RadioRoles.ap
  )
    return (
      <>
        <RadioUnsupportedNotice reading={state.reading} />
        <RadioReadingDetails state={state} />
      </>
    );
  if (tab === 'Resumo') return <RadioIdentity state={state} />;
  if (tab === 'Enlace' && state.device.role === RadioRoles.ptp)
    return (
      <KeyValues
        rows={[
          ['Sinal', metric(state.reading, 'signal')],
          ['SNR', metric(state.reading, 'snr')],
        ]}
      />
    );
  if (tab === 'Clientes') {
    if (state.reading.perspective === 'CPE')
      return <RadioUnsupportedNotice reading={state.reading} />;
    return (
      <>
        <RadioClients state={state} />
        {pagination}
        {radioClientsNeedReopen(state, now) && (
          <div className="actions">
            <RadioReopen state={state} />
          </div>
        )}
      </>
    );
  }
  if (tab === 'Interfaces')
    return (
      <>
        <RadioInterfaces state={state} />
        <RadioReadingDetails state={state} />
      </>
    );
  return (
    <>
      <RadioMetricsBody state={state} tab={tab} />
      {tab === 'Rádio' && (
        <div className="actions">
          <RadioReopen state={state} />
        </div>
      )}
    </>
  );
}
function radioClientsNeedReopen({ reading, radio }: Ready, now: number) {
  return (
    reading.perspective !== 'AP' ||
    radio.view?.more ||
    now - Date.parse(reading.registration_at || reading.observed_at) > 300_000
  );
}

function readingBlockState(
  state: Ready,
  content: ReactNode,
  tab: string,
  retry: () => void,
): DataState {
  if (state.radio.error)
    return {
      state: 'failed',
      reason: equipmentRadioError(
        state,
        tab === 'Clientes' ? state.reading.registration_at : undefined,
      ),
      technical: equipmentRadioTechnical(state),
      retry,
      disabled: state.blocked,
      previous: content,
    };
  const refreshing = state.radio.busy && !state.radio.background;
  return { state: refreshing ? 'refreshing' : 'ready', content };
}
export function RadioEquipmentView({
  state,
  tab,
  subTab,
  onSubTab,
  retry,
  limits,
  interfaces,
  pagination,
}: ViewProps) {
  const now = useDisplayNow();
  if (state.device.role === RadioRoles.ap && tab === 'Monitoramento') {
    return (
      <APMonitoringTab
        state={state}
        interfaces={interfaces}
        subTab={subTab}
        onSubTab={onSubTab}
      />
    );
  }
  if (tab === 'Resumo') return <APAwareSummary state={state} />;
  const header = radioBlockHeader(state, tab, now);
  const content = (
    <RadioEquipmentBody
      state={state}
      tab={tab}
      limits={limits}
      interfaces={interfaces}
      pagination={pagination}
    />
  );
  const grid = tab === 'Rádio' || tab === 'Enlace';
  return (
    <div className={grid ? 'grid' : ''}>
      {tab === 'Clientes' && <APMapNotice state={state} />}
      <DataBlock
        {...header}
        data={readingBlockState(state, content, tab, retry)}
      />
      {tab === 'Rádio' && (
        <>
          {interfaces}
          {limits}
        </>
      )}
      {tab === 'Enlace' && (
        <DataBlock
          title={
            state.device.role === RadioRoles.ptp
              ? 'Lado B'
              : 'Ao vivo do enlace'
          }
          source="serviço local"
          data={{ state: 'unbuilt', slice: 'L07-DRV' }}
        />
      )}
    </div>
  );
}

function APAwareSummary({ state }: { state: Ready }) {
  return (
    <>
      {isAPStationMode(state) && <APStationNotice reading={state.reading} />}
      <APMapNotice state={state} />
      <RadioSummary state={state} />
    </>
  );
}

function radioBlockHeader(state: Ready, tab: string, now: number) {
  if (
    tab === 'Clientes' &&
    state.reading.perspective === 'AP' &&
    !isAPStationMode(state)
  ) {
    const at = state.reading.registration_at ?? state.reading.observed_at;
    const live =
      state.device.fingerprint && !state.radio.error && !state.blocked;
    return {
      title: 'Clientes conectados',
      source: live ? 'SSH · ao vivo' : 'SSH',
      age: live
        ? `a cada ${AP_REGISTRATION_INTERVAL_SECONDS} s`
        : readingAge(at, now),
    };
  }
  const title =
    tab === 'Clientes'
      ? 'Clientes conectados'
      : state.device.role === RadioRoles.ptp && tab === 'Enlace'
        ? 'Lado A'
        : tab;
  return {
    title,
    source: 'SSH',
    age: readingAge(
      state.reading.observed_at,
      state.device.role === RadioRoles.cpe ? Date.now() : now,
    ),
  };
}
