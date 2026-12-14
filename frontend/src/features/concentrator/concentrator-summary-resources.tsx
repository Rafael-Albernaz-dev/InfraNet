import type { PPReadResult } from '../../platform/wails/presentation';
import { ConcBlock, ConcSummary } from './concentrator-blocks';
import { concFields, matchingRows, value } from './concentrator-fields';

function metric(raw: string | undefined, unit: string) {
  return raw ? value(`${raw} ${unit}`) : value();
}

function usedMemory(free: string | undefined, total: string | undefined) {
  const available = Number(free);
  const size = Number(total);
  if (!free || !Number.isFinite(available) || !(size > 0) || available > size)
    return value();
  return metric(String(Math.round((100 * (size - available)) / size)), '%');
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
    <ConcBlock title="Recursos e saúde" result={result}>
      <ConcSummary
        fields={resources}
        columns={[
          ['CPU', (row) => metric(row.cpu, '%')],
          [
            'Memória em uso',
            (row) => usedMemory(row['free-memory'], row['total-memory']),
          ],
          [
            'Disco livre',
            () =>
              value(
                undefined,
                'A leitura de saúde não informa o espaço em disco',
              ),
          ],
          ['Tensão', () => sensor(sensors.get('voltage'), 'V', 'V')],
          ['Temperatura', () => sensor(sensors.get('temperature'), 'C', '°C')],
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
