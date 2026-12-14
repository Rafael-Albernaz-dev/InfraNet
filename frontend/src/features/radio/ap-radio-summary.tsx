import type { RadioReading } from '../equipment/radio-api';
import { FieldValue } from '../../shared/format/field-value';
import { PPPReadingAge } from '../pppoe/ppp-reading-age';
import { readingAge } from '../equipment/equipment-reading-format';
import { SummaryValues } from '../equipment/equipment-summary-common';
import { formatMetric } from '../equipment/network-format';
import { radioReadingSource } from './radio-reading-source';
import { DeviceLink } from '../../shared/ui/ResourceLink';
import {
  averageRadioClientMetric,
  primaryRadioInterface,
  radioMetric,
} from './radio-table-format';

function metricValue(
  metrics: RadioReading['metrics'],
  name: string,
  alternate?: string,
) {
  const metric =
    radioMetric(metrics, name) ||
    (alternate ? radioMetric(metrics, alternate) : undefined);
  return metric ? formatMetric(metric.value, metric.unit) : missing;
}

const missing = 'Não informado nesta leitura';

function registrationValue(value: string | number, age: string) {
  if (!age || value === missing) return value;
  return (
    <>
      {value} <small className="muted">· {age}</small>
    </>
  );
}

function registeredClients(reading: RadioReading) {
  const linked = new Set(
    reading.clients.flatMap((client) => (client.cpe_id ? [client.cpe_id] : [])),
  );
  return (
    <>
      {reading.clients.length}{' '}
      <small className="muted">· {linked.size} com CPE vinculada</small>
    </>
  );
}

function registrationMetric(
  reading: RadioReading,
  key: string,
  age: string,
  alternate?: string,
) {
  if (reading.perspective !== 'AP')
    return metricValue(reading.metrics, key, alternate);
  return registrationValue(
    averageRadioClientMetric(reading.clients, key, alternate) ?? missing,
    age,
  );
}

function channelText(reading: RadioReading) {
  const iface = primaryRadioInterface(reading.interfaces);
  const frequency = radioMetric(iface?.metrics ?? [], 'frequency');
  const channel = frequency
    ? formatMetric(frequency.value, frequency.unit)
    : iface?.channel;
  return [channel, iface?.configured_width].filter(Boolean).join(' · ');
}
export function APRadioSummary({ reading }: { reading: RadioReading }) {
  const iface = primaryRadioInterface(reading.interfaces);
  const metrics = iface?.metrics ?? [];
  const noise = radioMetric(metrics, 'noise');
  const ap = reading.perspective === 'AP';
  const registrationAge = readingAge(
    reading.registration_at || reading.observed_at,
  );
  return (
    <SummaryValues
      title="Rádio"
      source={radioReadingSource(reading)}
      age={readingAge(reading.observed_at)}
      rows={[
        [
          'Clientes',
          ap ? (
            registeredClients(reading)
          ) : (
            <FieldValue reason="Não se aplica em modo estação" />
          ),
          ap && (
            <DeviceLink
              id={reading.device_id}
              name={reading.device_name || reading.device_id}
              tab="Clientes"
              as="link"
            >
              Ver clientes
            </DeviceLink>
          ),
        ],
        [
          'Frequência',
          channelText(reading) || (
            <FieldValue reason="Frequência e largura ausentes na leitura" />
          ),
        ],
        [
          'Leitura',
          <PPPReadingAge at={reading.registration_at || reading.observed_at} />,
        ],
        ['SSID', iface?.ssid || missing],
        [
          ap ? 'Sinal médio' : 'Sinal',
          registrationMetric(reading, 'signal', registrationAge),
        ],
        [
          ap ? 'CCQ médio' : 'CCQ',
          registrationMetric(reading, 'ccq', registrationAge, 'ccq_tx'),
        ],
        ['Ruído', noise ? formatMetric(noise.value, noise.unit) : missing],
      ]}
    />
  );
}
