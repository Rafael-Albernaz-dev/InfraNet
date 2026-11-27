import type { PPReadResult } from '../../platform/wails/presentation';
import { LastConcentratorReboot } from './concentrator-system-inventory';
import { ConcBlock, ConcSummary } from './concentrator-blocks';
import { concFields, value, type Column } from './concentrator-fields';

const noField = 'Esta versão do RouterOS não informa';
const integers = new Intl.NumberFormat('pt-BR');

function resourceValue(raw?: string) {
  return value(raw, noField);
}

type ResourceFormats = {
  uptime: (raw: string) => string;
  size: (raw?: string) => string | undefined;
};

function capacity(left?: string, right?: string) {
  if (left && right) return resourceValue(`${left} livres de ${right}`);
  if (left) return resourceValue(`${left} livres`);
  return resourceValue(right && `${right} no total`);
}

function count(raw?: string) {
  return resourceValue(
    raw && /^\d+$/.test(raw) ? integers.format(BigInt(raw)) : raw,
  );
}

function fields(
  format: ResourceFormats,
  evidence: string | undefined,
): readonly Column[] {
  return [
    [
      'Ligado há',
      (row) => resourceValue(row.uptime && format.uptime(row.uptime)),
    ],
    [
      'Último reinício',
      (row) => (
        <LastConcentratorReboot at={row['reboot-at']} reason={evidence} />
      ),
    ],
    [
      'Memória',
      (row) =>
        capacity(
          format.size(row['free-memory']),
          format.size(row['total-memory']),
        ),
    ],
    ['CPU', (row) => resourceValue(row.cpu)],
    ['Núcleos', (row) => count(row['cpu-count'])],
    [
      'Frequência atual da CPU',
      (row) => resourceValue(row['cpu-frequency']?.replace(/\s*MHz$/i, ' MHz')),
    ],
    ['Uso da CPU', (row) => resourceValue(row['cpu-load'])],
    [
      'Disco',
      (row) =>
        capacity(
          format.size(row['free-hdd-space']),
          format.size(row['total-hdd-space']),
        ),
    ],
    [
      'Setores gravados desde o reinício',
      (row) => count(row['write-sect-since-reboot']),
    ],
    ['Total de setores gravados', (row) => count(row['write-sect-total'])],
    ['Blocos defeituosos', (row) => resourceValue(row['bad-blocks'])],
    ['Arquitetura', (row) => resourceValue(row['architecture-name'])],
    ['Modelo da placa', (row) => resourceValue(row['board-name'])],
    ['Versão do RouterOS', (row) => resourceValue(row.version)],
    ['Data da compilação', (row) => resourceValue(row['build-time'])],
    [
      'Versão mínima do RouterOS',
      (row) => resourceValue(row['factory-software']),
    ],
  ];
}

export function ConcentratorResources({
  result,
  format,
  evidence,
}: {
  result: PPReadResult;
  format: ResourceFormats;
  evidence?: string;
}) {
  return (
    <ConcBlock title="Recursos" result={result}>
      <ConcSummary
        fields={concFields(result, 'resources')}
        columns={fields(format, evidence)}
      />
    </ConcBlock>
  );
}
