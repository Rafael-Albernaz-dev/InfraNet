import type {
  RadioClient,
  RadioInterface,
  RadioMetric,
} from '../equipment/radio-api';
import { formatMetric } from '../equipment/network-format';
export function radioMetric(metrics: RadioMetric[], name: string) {
  return metrics.find((m) => m.name === name && m.quality !== 'unavailable');
}
export function primaryRadioInterface(interfaces: RadioInterface[]) {
  return interfaces.find((candidate) => !candidate.master) ?? interfaces[0];
}
export function averageRadioClientMetric(
  clients: RadioClient[],
  name: string,
  alternate?: string,
) {
  const samples = clients.flatMap(({ metrics }) => {
    const metric =
      radioMetric(metrics, name) ||
      (alternate ? radioMetric(metrics, alternate) : undefined);
    return metric ? [metric] : [];
  });
  if (!samples.length) return undefined;
  return formatMetric(
    samples.reduce((sum, sample) => sum + sample.value, 0) / samples.length,
    samples[0].unit,
  );
}
export function radioRatePair(metrics: RadioMetric[]) {
  const tx = radioMetric(metrics, 'rate_tx'),
    rx = radioMetric(metrics, 'rate_rx');
  if (!tx || !rx || tx.unit !== rx.unit) return 'Não informado nesta leitura';
  return `${formatMetric(tx.value, tx.unit).replace(' ' + tx.unit, '')}/${formatMetric(rx.value, rx.unit)}`;
}
export function radioSignalPair(metrics: RadioMetric[]) {
  const tx = radioMetric(metrics, 'remote_signal')?.value;
  const rx = radioMetric(metrics, 'signal')?.value;
  const txReason =
    tx == null ? 'O AP não informa o sinal desta CPE' : undefined;
  const rxReason =
    rx == null ? 'O AP não informou o sinal recebido' : undefined;
  const unit = tx != null || rx != null ? ' dBm' : '';
  return {
    rx,
    text: (tx ?? '—') + ' / ' + (rx ?? '—') + unit,
    txText: tx == null ? '—' : formatMetric(tx, 'dBm'),
    rxText: rx == null ? '—' : formatMetric(rx, 'dBm'),
    txReason,
    rxReason,
    reason: [txReason, rxReason].filter(Boolean).join(' · ') || undefined,
  };
}
export function radioClientName(client: RadioClient) {
  if (!client.login) return 'Login não achado';
  return [client.login, client.session?.client].filter(Boolean).join(' · ');
}
