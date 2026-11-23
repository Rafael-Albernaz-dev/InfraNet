import type { RadioReading } from '../equipment/radio-api';
import { readingAge } from '../equipment/equipment-reading-format';
import { SummaryValues } from '../equipment/equipment-summary-common';
import { formatMetric } from '../equipment/network-format';
import { radioReadingSource } from './radio-reading-source';
import { radioMetric } from './radio-table-format';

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

function average(reading: RadioReading, name: string, alternate?: string) {
  const samples = reading.clients.flatMap(({ metrics }) => {
    const metric =
      radioMetric(metrics, name) ||
      (alternate ? radioMetric(metrics, alternate) : undefined);
    return metric ? [metric] : [];
  });
  if (!samples.length) return missing;
  return formatMetric(
    samples.reduce((sum, sample) => sum + sample.value, 0) / samples.length,
    samples[0].unit,
  );
}

function registrationValue(value: string | number, age: string) {
  if (!age || value === missing || value === '—') return value;
  return (
    <>
      {value} <small className="muted">· {age}</small>
    </>
  );
}

export function APRadioSummary({ reading }: { reading: RadioReading }) {
  const iface =
    reading.interfaces.find((candidate) => !candidate.master) ??
    reading.interfaces[0];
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
          registrationValue(ap ? reading.clients.length : '—', registrationAge),
        ],
        [
          'Frequência',
          frequency ? formatMetric(frequency.value, frequency.unit) : missing,
        ],
        ['SSID', iface?.ssid || missing],
        [
          ap ? 'Sinal médio' : 'Sinal',
          ap
            ? registrationValue(average(reading, 'signal'), registrationAge)
            : metricValue(reading.metrics, 'signal'),
        ],
        [
          ap ? 'CCQ médio' : 'CCQ',
          ap
            ? registrationValue(
                average(reading, 'ccq', 'ccq_tx'),
                registrationAge,
              )
            : metricValue(reading.metrics, 'ccq', 'ccq_tx'),
        ],
        ['Ruído', noise ? formatMetric(noise.value, noise.unit) : missing],
      ]}
    />
  );
}
