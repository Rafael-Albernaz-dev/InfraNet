import { useState } from 'react';
import type { PPReadResult } from '../../platform/wails/presentation';
import { Tabs } from '../../shared/ui/Tabs';
import { useEquipmentSnapshot } from '../equipment/equipment-snapshot';
import { displayPort } from '../equipment/equipment-port-format';
import { formatDate } from '../equipment/network-format';
import type { ConcentratorReaderProps } from '../pppoe/pppoe-diag-concentrator-read';
import { ConcBlock, ConcTable } from './concentrator-blocks';
import {
  flag,
  matchingRows,
  value,
  type Column,
  type Fields,
} from './concentrator-fields';
import { InventoryTable } from './concentrator-inventory-table';

type Table = readonly [
  kind: string,
  columns: readonly Column[],
  empty?: string,
];

function TablesByTab({
  result,
  label,
  tables,
}: {
  result: PPReadResult;
  label: string;
  tables: Record<string, Table>;
}) {
  const tabs = Object.keys(tables);
  const [selected, select] = useState(tabs[0]);
  const [kind, columns, empty] = tables[selected];
  return (
    <>
      <Tabs
        label={label}
        sub
        items={tabs.map((name) => [name, name])}
        value={selected}
        onChange={select}
      />
      <InventoryTable
        title={selected}
        result={result}
        kind={kind}
        columns={columns}
        empty={empty}
      />
    </>
  );
}

const dhcpTables: Record<string, Table> = {
  'DHCPv6 Bindings': [
    'dhcp6-bindings',
    [
      ['Prefixo delegado', (row) => value(row.prefix || row.address)],
      ['Servidor', 'server'],
      ['Validade', 'expires-after'],
      ['Estado', 'status'],
    ],
    'Nenhum binding DHCPv6.',
  ],
  'Leases v4': [
    'dhcp-leases',
    [
      ['Endereço', 'address'],
      ['MAC', 'mac-address'],
      ['Host', 'host-name'],
      ['Servidor', 'server'],
      ['Validade', 'expires-after'],
      ['Estado', 'status'],
    ],
    'Nenhuma concessão DHCP IPv4.',
  ],
  Servidores: [
    'dhcp-servers',
    [
      ['Servidor', 'name'],
      ['Interface', 'interface'],
      ['Pool', 'address-pool'],
      ['Validade', 'lease-time'],
    ],
    'Nenhum servidor DHCP IPv4.',
  ],
  Redes: [
    'dhcp-networks',
    [
      ['Rede', 'address'],
      ['Gateway', 'gateway'],
      ['DNS', 'dns-server'],
      ['Comentário', 'comment'],
    ],
  ],
};

const bridgeTables: Record<string, Table> = {
  Bridges: [
    'bridges',
    [
      ['Bridge', 'name'],
      ['MAC', 'mac-address'],
      ['MTU', 'mtu'],
      ['STP', 'protocol-mode'],
    ],
  ],
  Portas: [
    'bridge-ports',
    [
      ['Interface', 'interface'],
      ['Bridge', 'bridge'],
      ['VLAN padrão', 'pvid'],
      [
        'Estado',
        (row) => value(row.disabled === 'yes' ? 'Desativada' : 'Ativa'),
      ],
    ],
  ],
  VLANs: [
    'bridge-vlans',
    [
      ['Bridge', 'bridge'],
      ['VLAN', 'vlan-ids'],
      ['Com tag', (row) => value(row['current-tagged'] || row.tagged)],
      ['Sem tag', (row) => value(row['current-untagged'] || row.untagged)],
    ],
  ],
};

export function ConcentratorDHCP({ result }: { result: PPReadResult }) {
  return <TablesByTab result={result} label="DHCP" tables={dhcpTables} />;
}

export function ConcentratorBridge({ result }: { result: PPReadResult }) {
  return <TablesByTab result={result} label="Bridge" tables={bridgeTables} />;
}

export function ConcentratorSwitch({ result }: { result: PPReadResult }) {
  return (
    <>
      <div className="grid">
        <InventoryTable
          result={result}
          kind="switch-ports"
          hiddenColumns={['Switch', 'Hosts aprendidos']}
          title="Chip de switch"
          empty="Este modelo não informa portas de switch."
          columns={[
            ['Porta', 'name'],
            ['Switch', 'switch'],
            ['Modo VLAN', 'vlan-mode'],
            ['VLAN padrão', 'default-vlan-id'],
          ]}
        />
        <InventoryTable
          result={result}
          kind="switch-vlans"
          title="VLANs do switch"
          columns={[
            ['VLAN', 'vlan-id'],
            ['Portas com tag', 'ports'],
            ['Portas sem tag', 'untagged-ports'],
          ]}
        />
      </div>
      <div className="sp10" />
      <InventoryTable
        result={result}
        kind="switch-hosts"
        title="Hosts do switch"
        columns={[
          ['MAC', 'mac-address'],
          ['Porta', 'ports'],
          ['VLAN', 'vlan-id'],
          ['Visto há', 'age'],
        ]}
      />
    </>
  );
}

function opticalModule(row: Fields) {
  const present = flag(row['sfp-module-present']);
  if (present === 'Não') return value('Sem módulo');
  return value(
    [
      present && 'Presente',
      row['sfp-temperature'],
      row['sfp-rx-power'] && `RX ${row['sfp-rx-power']}`,
      row['sfp-tx-power'] && `TX ${row['sfp-tx-power']}`,
    ]
      .filter(Boolean)
      .join(' · '),
  );
}

export function ConcentratorPhysical({
  result,
  read,
}: {
  result: PPReadResult;
  read: ConcentratorReaderProps;
}) {
  const saved = useEquipmentSnapshot(
    read.profile,
    read.activation,
    read.device.id,
    read.device.revision,
    result.ended_at,
  );
  const ports = matchingRows(result, 'ethernet');
  const modules = new Map(
    matchingRows(result, 'sfp').map((row) => [row.name, row]),
  );
  const state = new Map(
    saved?.rows
      .filter((row) => row.kind === 'port')
      .map((row) => [row.name, row]),
  );
  const columns: Column[] = [
    ['Porta', 'name'],
    ['Link', (row) => value(row.running === 'yes' ? 'Ligada' : 'Sem link')],
    [
      'Velocidade / duplex',
      (row) =>
        value(
          row.rate
            ? [row.rate, row['full-duplex'] === 'yes' && 'full']
                .filter(Boolean)
                .join(' · ')
            : state.get(row.name)?.port &&
                displayPort(state.get(row.name)?.port),
        ),
    ],
    [
      'Autonegociação',
      (row) => value(flag(row['auto-negotiation']) || row['auto-negotiation']),
    ],
    ['Quedas de link 24 h', (row) => value(state.get(row.name)?.link_downs)],
    [
      'Última queda',
      (row) =>
        value(
          state.get(row.name)?.source_at &&
            formatDate(state.get(row.name)?.source_at),
        ),
    ],
    [
      'Erros 24 h',
      (row) => {
        const savedPort = state.get(row.name);
        const errors = [savedPort?.rx_errors, savedPort?.tx_errors];
        return value(
          errors.every((error) => /^\d+$/.test(error || ''))
            ? (BigInt(errors[0] || '0') + BigInt(errors[1] || '0')).toString()
            : undefined,
        );
      },
    ],
  ];
  if (ports.some((row) => row['default-name']?.startsWith('sfp'))) {
    columns.push([
      'Módulo SFP (sinal, temperatura)',
      (row) =>
        row['default-name']?.startsWith('sfp') ? opticalModule(row) : null,
    ]);
  }
  return (
    <ConcBlock title="Portas físicas" result={result}>
      {ports.length ? (
        <ConcTable
          title="Portas físicas"
          hiddenColumns={['Autonegociação']}
          columns={columns}
          rows={ports.map((row) => ({ ...row, ...modules.get(row.name) }))}
        />
      ) : (
        <p>Nenhuma porta física informada.</p>
      )}
    </ConcBlock>
  );
}
