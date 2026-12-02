import { useState } from 'react';
import type { PPReadResult } from '../../platform/wails/presentation';
import { Button } from '../../shared/ui/Button';
import { DataBlock } from '../../shared/ui/DataBlock';
import { formatDate, formatDuration } from '../equipment/network-format';
import {
  ConcentratorRead,
  type ConcentratorReaderProps,
} from '../pppoe/pppoe-diag-concentrator-read';
import { ConcBlock, ConcSummary } from './concentrator-blocks';
import {
  concFields,
  flag,
  matchingRows,
  value,
  type Column,
} from './concentrator-fields';
import { InventoryTable } from './concentrator-inventory-table';
import { useConcentratorTime } from './concentrator-time';

const hardware = {
  PCI: [
    'resource-pci',
    [
      ['Dispositivo', 'name'],
      ['Fabricante', 'vendor'],
      ['IRQ', 'irq'],
    ],
  ],
  USB: [
    'resource-usb',
    [
      ['Dispositivo', 'name'],
      ['Fabricante', 'vendor'],
      ['Velocidade', 'speed'],
    ],
  ],
  IRQ: [
    'resource-irq',
    [
      ['IRQ', 'irq'],
      ['Usuário', 'users'],
      ['Núcleo', 'cpu'],
      ['Contagem', 'count'],
    ],
  ],
} as const;
type Hardware = keyof typeof hardware;
const hardwareTypes = Object.keys(hardware) as Hardware[];

export function ConcentratorHardware({ result }: { result: PPReadResult }) {
  const [section, select] = useState<Hardware>('PCI');
  const [kind, columns] = hardware[section];
  return (
    <section aria-label="Hardware">
      <div className="chips" aria-label="Tipo de hardware">
        {hardwareTypes.map((type) => (
          <Button
            key={type}
            aria-pressed={section === type}
            className={section === type ? 'on' : ''}
            onClick={() => select(type)}
          >
            {type}
          </Button>
        ))}
      </div>
      <InventoryTable
        result={result}
        kind={kind}
        columns={columns}
        title="Hardware"
        empty={`Este modelo não informa ${section}.`}
      />
    </section>
  );
}

export function ConcentratorHistory({ result }: { result: PPReadResult }) {
  const legacy = result.remote_version?.startsWith('6.');
  const columns: readonly Column[] = [
    [
      'Quando',
      (row) =>
        value(row.time, legacy ? 'Esta versão não informa a hora' : undefined),
    ],
    ['O que mudou', 'action'],
    ['Por', 'by'],
    ['Permissão', 'policy'],
    ['Pode desfazer', (row) => value(flag(row.undoable))],
  ];
  return (
    <>
      <InventoryTable
        result={result}
        kind="history"
        title="Alterações"
        columns={columns}
        empty="Nenhuma alteração registrada."
      />
      {legacy && (
        <p className="muted">
          RouterOS 6 não informa a hora de cada alteração.
        </p>
      )}
    </>
  );
}

export function ConcentratorLicense({ result }: { result: PPReadResult }) {
  return (
    <ConcBlock title="Licença" result={result}>
      <ConcSummary
        fields={concFields(result, 'license')}
        columns={[
          ['Nível', (row) => value(row.nlevel || row.level)],
          ['Software ID', 'software-id'],
          ['Recursos liberados', 'features'],
        ]}
      />
    </ConcBlock>
  );
}

export function ConcentratorCores({ result }: { result: PPReadResult }) {
  return (
    <InventoryTable
      result={result}
      kind="resource-cores"
      title="CPU por núcleo"
      columns={[
        ['Núcleo', 'cpu'],
        ['Uso', 'load'],
        ['Interrupções', 'irq'],
      ]}
    />
  );
}

const rebootLabel: Record<string, string> = {
  'power-outage': 'provável queda de energia',
  'kernel-failure': 'provável falha no kernel',
  watchdog: 'watchdog',
  'unexpected-shutdown': 'desligamento sem encerramento normal',
};

export function LastConcentratorReboot({
  at,
  reason,
}: {
  at?: string;
  reason?: string;
}) {
  const now = useConcentratorTime();
  const seconds = at && Math.max(0, Math.floor((now - Date.parse(at)) / 1000));
  if (!at || typeof seconds !== 'number' || !Number.isFinite(seconds))
    return value();
  return (
    <span>
      {formatDate(at)} · há {formatDuration(seconds)}
      {reason && rebootLabel[reason] && (
        <> · segundo o log: {rebootLabel[reason]}</>
      )}
    </span>
  );
}

export function ConcentratorCPUProfile({
  read,
}: {
  read: ConcentratorReaderProps;
}) {
  const [request, measure] = useState(0);
  return (
    <DataBlock
      title="O que usa a CPU"
      source="SSH"
      data={{
        state: 'ready',
        content: (
          <>
            <p>Mede por 5 s (Tools › Profile).</p>
            <Button
              disabled={Boolean(read.blockReason)}
              onClick={() => measure((old) => old + 1)}
            >
              Medir agora
            </Button>
            {request > 0 && (
              <ConcentratorRead
                key={request}
                {...read}
                scope="conc-cpu-profile"
                title="Perfil da CPU"
                embedded
                once
              >
                {(result) => (
                  <InventoryTable
                    result={result}
                    kind="cpu-profile"
                    title="Perfil da CPU"
                    columns={[
                      ['Tarefa', 'name'],
                      ['Uso', 'usage'],
                    ]}
                  />
                )}
              </ConcentratorRead>
            )}
          </>
        ),
      }}
    />
  );
}

export function ConcentratorUserGroups({ result }: { result: PPReadResult }) {
  const users = matchingRows(result, 'users');
  return (
    <InventoryTable
      result={result}
      kind="user-groups"
      title="Grupos"
      columns={[
        ['Grupo', 'name'],
        ['Permissões', 'policy'],
        [
          'Usuários',
          (row) => users.filter((user) => user.group === row.name).length,
        ],
      ]}
    />
  );
}

export function ConcentratorSSHKeys({ result }: { result: PPReadResult }) {
  const privateKeys = concFields(result, 'ssh-private').count;
  return (
    <>
      <InventoryTable
        result={result}
        kind="ssh-keys"
        title="Chaves SSH"
        empty="Nenhuma chave SSH cadastrada."
        columns={[
          ['Usuário', 'user'],
          ['Tipo', (row) => value(row['key-type'] || row.type)],
          ['Bits', 'bits'],
          ['Comentário', (row) => value(row.comment || row['key-owner'])],
        ]}
      />
      <p className="muted">
        Chaves privadas guardadas no roteador: {value(privateKeys)}.
      </p>
    </>
  );
}
