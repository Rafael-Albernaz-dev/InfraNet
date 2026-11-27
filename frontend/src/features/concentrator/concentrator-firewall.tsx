import type { PPReadResult } from '../../platform/wails/presentation';
import { Button } from '../../shared/ui/Button';
import { Pager } from '../../shared/ui/Pager';
import { useEffect, useState } from 'react';
import {
  ConcentratorRead,
  type ConcentratorReaderProps,
} from '../pppoe/pppoe-diag-concentrator-read';
import { formatRouterSize } from '../equipment/network-format';
import { ConcBlock, ConcTable } from './concentrator-blocks';
import {
  concFields,
  matchingRows,
  value,
  type Column,
  type Fields,
} from './concentrator-fields';
import { InventoryTable } from './concentrator-inventory-table';

const counters: readonly Column[] = [
  ['Comentário', 'comment'],
  ['Pacotes', (row) => value(formatPackets(row.packets))],
  ['Bytes', (row) => value(formatRouterSize(row.bytes))],
];
const base: readonly Column[] = [
  ['Chain', 'chain'],
  ['Ação', 'action'],
];
const integer = new Intl.NumberFormat('pt-BR');

function formatPackets(raw?: string) {
  const normalized = raw?.replace(/ /g, '');
  return normalized && /^\d+$/.test(normalized)
    ? integer.format(BigInt(normalized))
    : raw;
}

const firewall = {
  Filter: ['conc-firewall-filter', 'firewall-filter'],
  NAT: ['conc-firewall-nat', 'firewall-nat'],
  Mangle: ['conc-firewall-mangle', 'firewall-mangle'],
} as const;

function firewallColumns(tab: keyof typeof firewall): readonly Column[] {
  const endpoints: readonly Column[] = [
    [
      'Origem',
      (row) =>
        value(
          row['src-address'] || row['src-address-list'],
          'Sem origem especificada',
        ),
    ],
    [
      'Destino',
      (row) =>
        value(
          row['dst-address'] || row['dst-address-list'],
          'Sem destino especificado',
        ),
    ],
  ];
  if (tab === 'Mangle')
    return [
      ...base,
      [
        'Marca',
        (row) =>
          value(
            row['new-connection-mark'] ||
              row['new-packet-mark'] ||
              row['new-routing-mark'],
          ),
      ],
      ...counters,
    ];
  const details: Column =
    tab === 'Filter'
      ? [
          'Protocolo / porta',
          (row) =>
            value(
              [row.protocol, row['dst-port'] || row['src-port']]
                .filter(Boolean)
                .join(' '),
              'Sem restrição de protocolo ou porta',
            ),
        ]
      : [
          'Para',
          (row) =>
            value(
              [row['to-addresses'], row['to-ports']].filter(Boolean).join(':'),
              'Sem tradução explícita de endereço ou porta',
            ),
        ];
  return [...base, ...endpoints, details, ...counters];
}

export function FirewallRules({
  read,
  tab,
}: {
  read: ConcentratorReaderProps;
  tab: keyof typeof firewall;
}) {
  const [scope, kind] = firewall[tab];
  const title = `Firewall ${tab}`;
  return (
    <ConcentratorRead {...read} scope={scope} title={title} embedded>
      {(result) => (
        <ConcBlock title={title} result={result}>
          <ConcTable
            title={title}
            rows={matchingRows(result, kind)}
            columns={firewallColumns(tab)}
            disabledRows
          />
          <p className="muted">
            Contadores ao vivo a cada{' '}
            {result.availability?.cadence === '10s'
              ? '10 s · limite de CPU atingido'
              : '2 s'}
            .
          </p>
        </ConcBlock>
      )}
    </ConcentratorRead>
  );
}

export function FirewallAddressLists({
  read,
}: {
  read: ConcentratorReaderProps;
}) {
  return (
    <ConcentratorRead
      {...read}
      scope="conc-address-lists"
      title="Firewall Address Lists"
      embedded
    >
      {(result) => <AddressLists read={read} result={result} />}
    </ConcentratorRead>
  );
}

function AddressLists({
  read,
  result,
}: {
  read: ConcentratorReaderProps;
  result: PPReadResult;
}) {
  const [selected, select] = useState('');
  const names = matchingRows(result, 'address-lists');
  const list =
    names.find((row) => row.name === selected)?.name || names[0]?.name;
  return (
    <>
      <InventoryTable
        result={result}
        kind="address-lists"
        title="Firewall Address Lists"
        empty="Nenhuma lista de endereços."
        columns={[
          ['Lista', 'name'],
          ['Entradas', 'count'],
          ['Dinâmicas', 'dynamic'],
          ['Com tempo', 'timed'],
        ]}
      />
      {list && (
        <>
          <div className="sp10" />
          <div className="chips" aria-label="Listas de endereços">
            {names.map(({ name }) => (
              <Button
                key={name}
                className={name === list ? 'on' : ''}
                aria-pressed={name === list}
                onClick={() => select(name || '')}
              >
                {name}
              </Button>
            ))}
          </div>
          <AddressPage key={list} read={read} list={list} />
        </>
      )}
    </>
  );
}

function AddressPage({
  read,
  list,
}: {
  read: ConcentratorReaderProps;
  list: string;
}) {
  const [input, setInput] = useState('');
  const [selection, setSelection] = useState({ search: '', page: 0 });
  useEffect(() => {
    const timer = setTimeout(() => {
      setSelection((old) =>
        old.search === input ? old : { search: input, page: 0 },
      );
    }, 300);
    return () => clearTimeout(timer);
  }, [input]);
  const title = `Endereços de ${list}`;
  const changePage = (page: number) => setSelection({ ...selection, page });
  return (
    <>
      <div className="bar">
        <input
          type="search"
          aria-label="Buscar na lista inteira"
          placeholder="Buscar na lista inteira"
          value={input}
          onChange={(event) => setInput(event.target.value)}
          maxLength={85}
        />
      </div>
      <ConcentratorRead
        {...read}
        scope="conc-address-list-page"
        title={title}
        embedded
        addressQuery={JSON.stringify({ list, ...selection })}
      >
        {(result) => (
          <AddressResults
            result={result}
            title={title}
            selection={selection}
            changePage={changePage}
          />
        )}
      </ConcentratorRead>
      <p className="muted">Os endereços ficam neste computador.</p>
    </>
  );
}

const addressColumns: readonly Column[] = [
  ['Endereço', 'address'],
  [
    'Login PPPoE (sessão com este IP)',
    (row) => value(row.login, 'Sem sessão com este IP agora'),
  ],
  [
    'Dinâmica',
    (row: Fields) => value(row.dynamic === 'yes' ? 'dinâmica' : undefined),
  ],
  ['Validade', 'timeout'],
  ['Comentário', 'comment'],
];

function AddressResults({
  result,
  title,
  selection,
  changePage,
}: {
  result: PPReadResult;
  title: string;
  selection: { search: string; page: number };
  changePage: (page: number) => void;
}) {
  const meta = concFields(result, 'address-page');
  const total = Math.ceil(Number(meta.total) / Number(meta.limit));
  return (
    <>
      <InventoryTable
        result={result}
        kind="address-list"
        title={title}
        columns={addressColumns}
        empty={
          selection.search
            ? 'Nenhum endereço corresponde à busca.'
            : 'Lista vazia.'
        }
      />
      {(total > 1 || selection.page > 0) && (
        <Pager
          page={selection.page + 1}
          total={total}
          first={() => changePage(0)}
          next={() => changePage(selection.page + 1)}
        />
      )}
    </>
  );
}
