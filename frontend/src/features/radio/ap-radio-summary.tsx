import type { RadioReading } from '../equipment/radio-api';
import { FieldValue } from '../../shared/format/field-value';
import { readingAge } from '../equipment/equipment-reading-format';
import { SummaryValues } from '../equipment/equipment-summary-common';
import { formatMetric } from '../equipment/network-format';
import { radioReadingSource } from './radio-reading-source';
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

export function APRadioSummary({ reading }: { reading: RadioReading }) {
  const iface = primaryRadioInterface(reading.interfaces);
  const metrics = iface?.metrics ?? [];
  const frequency = radioMetric(metrics, 'frequency');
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
            registrationValue(reading.clients.length, registrationAge)
          ) : (
            <FieldValue reason="Não se aplica em modo estação" />
          ),
        ],
        [
          'Frequência',
          frequency ? formatMetric(frequency.value, frequency.unit) : missing,
        ],
        ['SSID', iface?.ssid || missing],
        [
          ap ? 'Sinal médio' : 'Sinal',
          ap
            ? registrationValue(
                averageRadioClientMetric(reading.clients, 'signal') ?? missing,
                registrationAge,
              )
            : metricValue(reading.metrics, 'signal'),
        ],
        [
          ap ? 'CCQ médio' : 'CCQ',
          ap
            ? registrationValue(
                averageRadioClientMetric(reading.clients, 'ccq', 'ccq_tx') ??
                  missing,
                registrationAge,
              )
            : metricValue(reading.metrics, 'ccq', 'ccq_tx'),
        ],
        ['Ruído', noise ? formatMetric(noise.value, noise.unit) : missing],
      ]}
    />
  );
}
