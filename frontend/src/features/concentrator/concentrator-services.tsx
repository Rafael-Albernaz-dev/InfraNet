import type { PPReadResult } from '../../platform/wails/presentation';
import { ConcBlock, ConcTable } from './concentrator-blocks';
import {
  concFields,
  matchingRows,
  value,
  type Column,
  type Fields,
} from './concentrator-fields';

function enabled(raw?: string) {
  if (raw === 'yes' || raw === 'true') return 'Ligado';
  if (raw === 'no' || raw === 'false') return 'Desligado';
  return raw;
}

const columns: Column[] = [
  ['Serviço', 'name'],
  ['Porta', 'port'],
  ['Estado', (row) => value(enabled(row.disabled === 'yes' ? 'no' : 'yes'))],
  [
    'Aceita de',
    (row) =>
      row.disabled === 'yes'
        ? value(undefined, 'Serviço desligado')
        : value(row.open === 'yes' ? 'Qualquer endereço' : row.address),
  ],
  [
    'VRF',
    (row) =>
      value(
        row.vrf,
        row.legacy
          ? 'Este RouterOS v6 não informa VRF em serviços'
          : 'Esta versão do RouterOS não informa a VRF deste serviço',
      ),
  ],
  [
    'Atenção',
    (row) =>
      row.open === 'yes' ? (
        <span className="st-aviso">Ligado e aberto a qualquer endereço</span>
      ) : (
        value(undefined, 'Nada a avisar')
      ),
  ],
];

const otherServices = [
  ['SNMP', 'snmp', 'trap-target'],
  ['MAC-Telnet', 'mac-telnet', 'allowed-interface-list'],
  ['MAC-WinBox', 'mac-winbox', 'allowed-interface-list'],
  ['Descoberta de vizinhos', 'neighbors', 'discover-interface-list'],
  ['Servidor de teste de banda', 'bandwidth-server', 'authenticate'],
  ['Proxy web', 'proxy', 'port'],
  ['Socks', 'socks', 'port'],
  ['UPnP', 'upnp', ''],
] as const;

function otherAccess(result: PPReadResult): Fields[] {
  return otherServices.map(([name, kind, reference]) => {
    const fields = concFields(result, kind);
    const interfaces =
      fields['allowed-interface-list'] ?? fields['discover-interface-list'];
    const interfaceStatus = interfaces === 'none' ? 'no' : 'yes';
    const active = interfaces === undefined ? fields.enabled : interfaceStatus;
    return {
      name,
      enabled: enabled(active),
      reference: fields[reference],
      unrestricted: interfaces === 'all' ? 'yes' : undefined,
    };
  });
}

export function ConcentratorServices({ result }: { result: PPReadResult }) {
  const rows = matchingRows(result, 'ip-services').map((row) => ({
    ...row,
    legacy: result.remote_version?.startsWith('6.') ? 'yes' : undefined,
  }));
  return (
    <>
      <ConcBlock title="Serviços do roteador" result={result}>
        <ConcTable
          disabledRows
          title="Serviços do roteador"
          columns={columns}
          rows={rows}
        />
        <p className="muted">
          Ligado e aberto a qualquer endereço aparece com aviso.
        </p>
      </ConcBlock>
      <div className="sp10" />
      <ConcBlock title="Outros acessos" result={result}>
        <ConcTable
          title="Outros acessos"
          rows={otherAccess(result)}
          columns={[
            ['Recurso', 'name'],
            ['Estado', 'enabled'],
            [
              'Onde',
              (row) =>
                value(
                  row.reference,
                  row.enabled === 'Desligado' ? 'Recurso desligado' : undefined,
                ),
            ],
            [
              'Atenção',
              (row) =>
                row.unrestricted === 'yes' ? (
                  <span className="st-aviso">Todas as interfaces</span>
                ) : (
                  value(undefined, 'Nada a avisar')
                ),
            ],
          ]}
        />
      </ConcBlock>
    </>
  );
}
