import type { PPReadResult } from '../../platform/wails/presentation';
import { ConcBlock, ConcSummary } from './concentrator-blocks';
import { concFields, matchingRows, value } from './concentrator-fields';

function metric(raw: string | undefined, unit: string) {
  return raw ? value(`${raw} ${unit}`) : value();
}

function usedMemory(free: string | undefined, total: string | undefined) {
  if (!free || !total) return value();
  const mib = (bytes: number) =>
    (bytes / 1024 ** 2).toLocaleString('pt-BR', { maximumFractionDigits: 1 });
  return value(
    `${mib(Math.max(0, Number(total) - Number(free)))} / ${mib(Number(total))} MiB`,
  );
}

function sensor(raw: string | undefined, suffix: string, unit: string) {
  return metric(raw?.trim().replace(new RegExp(`\\s*${suffix}$`), ''), unit);
}

export function ConcentratorSummaryResources({
  result,
}: {
  result: PPReadResult;
}) {
  const resources = concFields(result, 'summary');
  const sensors = new Map(
    matchingRows(result, 'health-v7').map((row) => [row.name, row.value]),
  );
  return (
    <ConcBlock title="Recursos" result={result}>
      <ConcSummary
        fields={resources}
        columns={[
          ['CPU', (row) => metric(row.cpu, '%')],
          [
            'Memória em uso',
            (row) => usedMemory(row['free-memory'], row['total-memory']),
          ],
          ['Temperatura', () => sensor(sensors.get('temperature'), 'C', '°C')],
          ['Tensão', () => sensor(sensors.get('voltage'), 'V', 'V')],
          [
            'Latência / perda',
            (row) =>
              value(
                row.loss && (
                  <span title="Ping desta leitura">
                    {row.latency ? `${row.latency} ms` : '—'} / {row.loss} %
                  </span>
                ),
                'Ping indisponível nesta leitura',
              ),
          ],
        ]}
      />
    </ConcBlock>
  );
}
