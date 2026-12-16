import { StateNotice } from '../../shared/ui/StateNotice';
import { Button } from '../../shared/ui/Button';
import { ConfigSummary } from '../equipment/config-backup';
import { collectorMetricText } from '../equipment/collector-metrics';
import { EquipmentStateLabel } from '../equipment/equipment-state-label';
import { RadioAPPPP } from './radio-ap-ppp';
import { RadioCPEClient } from './radio-cpe-client';
import { RadioCPEIdentification } from './radio-cpe-identification';
import {
  radioServiceFailure,
  equipmentRadioError,
  equipmentRadioTechnical,
} from './radio-equipment-status';
import { RadioModes, RadioFamilies } from '../equipment/radio-contract';
import { RadioRoles } from '../equipment/radio-contract';
import type { RadioEquipmentState } from './radio-equipment-state';
import type { RadioReading } from '../equipment/radio-api';
import {
  SummaryAccess,
  SummaryPending,
  SummaryValues,
  EquipmentIdentityValue,
} from '../equipment/equipment-summary-common';
import { EquipmentSummaryRestarts } from '../equipment/equipment-summary-restarts';
import {
  formatEquipmentRole,
  formatDate,
  formatRouterDuration,
  formatMetric,
} from '../equipment/network-format';
import { readingAge } from '../equipment/equipment-reading-format';
import { APRadioSummary } from './ap-radio-summary';
import { APEquipmentLinks } from './ap-equipment-links';
import { radioRatePair } from './radio-table-format';
import { radioReadingSource } from './radio-reading-source';
import { primaryRadioInterface } from './radio-table-format';
import { DeviceLink } from '../../shared/ui/ResourceLink';
type Ready = RadioEquipmentState & { reading: RadioReading };
function metric(
  r: RadioReading,
  name: string,
  fallback?: number,
  unit?: string,
) {
  const m = r.metrics.find(
    (m) =>
      (m.name === name || (name === 'ccq' && m.name === 'ccq_tx')) &&
      m.quality !== 'unavailable',
  );
  return m ? formatMetric(m.value, m.unit) : formatMetric(fallback, unit || '');
}
export function RadioSummary({ state }: { state: Ready }) {
  const status = radioSummaryStatus(state);
  return (
    <>
      {status.error && radioServiceFailure(state) && (
        <StateNotice error>
          {status.error}{' '}
          <Button onClick={status.retry} disabled={status.disabled}>
            Tentar novamente
          </Button>
          <details className="det">
            <summary>Detalhe técnico</summary>
            {status.code}
          </details>
        </StateNotice>
      )}
      <RadioSummaryGrid state={state} />
    </>
  );
}

function RadioSummaryGrid({ state }: { state: Ready }) {
  const d = state.device,
    r = state.reading;
  const age = readingAge(r.observed_at);

  return (
    <div className="grid">
      {d.role === RadioRoles.ap && <APEquipmentLinks state={state} />}
      <RadioSummaryIdentity state={state} age={age} />
      {d.role === RadioRoles.cpe && (
        <RadioSummaryWireless state={state} age={age} />
      )}
      <SummaryValues
        title="Recursos"
        missingReason={
          r.family === RadioFamilies.intelbrasWOM
            ? 'Campo ausente na leitura da WOM'
            : undefined
        }
        source={radioReadingSource(r)}
        age={age}
        rows={[
          ['CPU', metric(r, 'cpu')],
          ['Memória em uso', metric(r, 'memory')],
          [
            'Temperatura',
            metric(r, 'temperature', d.monitoring?.temperature, '°C'),
          ],
          ['Tensão', metric(r, 'voltage', d.monitoring?.voltage, 'V')],
          ['Latência / perda', collectorMetricText(d)],
        ]}
      />
      {d.role === RadioRoles.ap ? (
        <APRadioSummary reading={r} />
      ) : (
        d.role !== RadioRoles.cpe && (
          <RadioSummaryWireless state={state} age={age} />
        )
      )}
      {d.role === RadioRoles.ap && <RadioAPPPP state={state} />}
      {d.role === RadioRoles.cpe && <RadioCPEClient state={state} summary />}
      {d.role === RadioRoles.ptp && (
        <SummaryPending title="Lado B" slice="L07-DRV" />
      )}
      <EquipmentSummaryRestarts
        profile={state.profile}
        activation={state.activation}
        device={d}
      />
      <ConfigSummary />
      <SummaryAccess device={d} edit={state.onAccess} />
    </div>
  );
}

function RadioSummaryIdentity({ state, age }: { state: Ready; age: string }) {
  const d = state.device;
  const r = state.reading;
  const status = radioSummaryStatus(state);
  if (radioServiceFailure(state)) status.error = undefined;
  if (d.role === RadioRoles.cpe) {
    return (
      <RadioCPEIdentification
        device={d}
        reading={r}
        age={age}
        status={status}
      />
    );
  }
  return (
    <SummaryValues
      title="Equipamento"
      status={status}
      age={age}
      rows={[
        [
          'Nome',
          <EquipmentIdentityValue
            device={d}
            identity={r.device_name === d.name ? r.device_name : d.identity}
          />,
        ],
        ['IP', d.address],
        ['Tipo', formatEquipmentRole(d.role)],
        ['Modelo', r.model || 'Não informado nesta leitura'],
        ['Versão', r.version || 'Não informado nesta leitura'],
        ['Estado', <EquipmentStateLabel device={d} />],
        ['Ligado há', formatRouterDuration(r.device_uptime)],
        [
          'Último reinício',
          d.last_reboot
            ? formatDate(d.last_reboot)
            : 'Não informado nesta leitura',
        ],
        ['Visto online por último', radioLastSeen(d)],
        ['Grupo', d.group_path || 'Sem grupo'],
      ]}
    />
  );
}

function radioLastSeen(d: Ready['device']) {
  if (d.pulse?.state === 'ONLINE' && !d.cpe_login) return 'agora';
  if (d.pulse?.last_reply) return formatDate(d.pulse.last_reply);
  return 'Nunca respondeu';
}

function radioSummaryStatus(state: Ready) {
  return {
    refreshing: state.radio.busy && !state.radio.background,
    error: state.radio.error ? equipmentRadioError(state) : undefined,
    code: state.radio.error ? equipmentRadioTechnical(state) : undefined,
    retry: () =>
      void state.radio.start(RadioModes.once, RadioFamilies.standalone),
    disabled: state.blocked,
  };
}

function RadioSummaryWireless({ state, age }: { state: Ready; age: string }) {
  const r = state.reading;
  const ap = state.devices?.find((d) => d.id === state.radio.view?.link?.ap_id);
  const iface = primaryRadioInterface(r.interfaces);
  const channel = r.metrics.find(
    (m) => m.name === 'frequency' && m.quality !== 'unavailable',
  );
  const frequency = [
    iface?.channel || (channel && formatMetric(channel.value, channel.unit)),
    iface?.configured_width,
  ]
    .filter(Boolean)
    .join(' · ');
  return (
    <SummaryValues
      title="Rádio"
      missingReason={
        r.family === RadioFamilies.intelbrasWOM
          ? 'Campo ausente na leitura da WOM'
          : undefined
      }
      source={radioReadingSource(r)}
      age={age}
      rows={[
        [
          'AP',
          ap ? (
            <DeviceLink id={ap.id} name={ap.name} as="link" />
          ) : (
            'Não informado nesta leitura'
          ),
        ],
        ['SSID', iface?.ssid],
        ['Frequência / largura', frequency || undefined],
        ['Distância', metric(r, 'distance')],
        ['Sinal', metric(r, 'signal')],
        ['Ruído', metric(r, 'noise')],
        ['SNR', metric(r, 'snr')],
        ['CCQ', metric(r, 'ccq')],
        ['Taxas (TX/RX)', radioRatePair(r.metrics)],
      ]}
    />
  );
}
