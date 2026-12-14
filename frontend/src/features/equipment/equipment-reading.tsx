import type { ReactNode } from 'react';
import { useRef, useState } from 'react';
import type { Device } from './equipment-api';
import { equipmentMessage } from './equipment-api';
import { readingAge, stamp } from './equipment-reading-format';
import { Summary } from './equipment-summary-blocks';
import { formatDate } from './network-format';
import type { ReadingUpdateStatus } from './reading-update-state';
import { Button } from '../../shared/ui/Button';
import { DataBlock } from '../../shared/ui/DataBlock';
import { DataTable } from '../../shared/ui/DataTable';
function classifyInterfaceKind(kind: string): string {
  const value = kind.toLowerCase();
  if (['ether', 'wlan', 'wifi', 'w60g', 'lte'].includes(value))
    return 'physical';
  if (value === 'vlan') return 'vlan';
  if (
    /^(wireguard|pptp|l2tp|ovpn|sstp|eoip|gre|ipip|6to4|6in4|vti|vxlan)/.test(
      value,
    )
  )
    return 'vpn';
  return 'other';
}
function InterfaceMetadata({ device }: { device: Device }) {
  const part = device.result!.interface_part;
  if (!part)
    return (
      <details className="det">
        <summary>Origem da listagem</summary>
        <p>Listagem da leitura anterior; escopo e contagens não registrados.</p>
      </details>
    );
  return (
    <details className="det">
      <summary>Origem da listagem</summary>
      <p>
        {part.status === 'stale'
          ? 'Última listagem válida preservada'
          : 'Interfaces estáticas'}{' '}
        ·{' '}
        {part.observed_at
          ? formatDate(part.observed_at)
          : 'Não informado nesta leitura'}
      </p>
      {['failed', 'stale'].includes(part.status) ? (
        <p>{equipmentMessage(part.code)}</p>
      ) : part.counts_known ? (
        <p>
          {device.result?.interfaces?.length || 0} de {part.eligible} estáticas
          · {part.dynamic} dinâmicas fora desta listagem · {part.total} no
          destino.
          {part.status === 'limited' &&
            ' Listagem limitada por volume ou tamanho: até 128 estáticas.'}
        </p>
      ) : (
        <p>Contagens não registradas nesta leitura.</p>
      )}
      {part.status === 'stale' && <p>{part.source}</p>}
    </details>
  );
}
function Interfaces({ device }: { device: Device }) {
  const [filter, setFilter] = useState('physical');
  const surface = useRef<HTMLDivElement>(null);
  const rows = (device.result?.interfaces || []).filter(
    (row) => classifyInterfaceKind(row.kind) === filter,
  );
  const content = (
    <div ref={surface} tabIndex={0} aria-label="Interfaces observadas">
      <DataTable tableId="reading">
        <thead>
          <tr>
            <th>Interface</th>
            <th>Tipo</th>
            <th>Estado</th>
          </tr>
        </thead>
        <tbody>
          {rows.map((row) => (
            <tr key={row.name}>
              <td>{row.name}</td>
              <td>{row.kind}</td>
              <td>
                {row.disabled ? 'Desativada' : row.running ? 'Ativa' : 'Parada'}
              </td>
            </tr>
          ))}
        </tbody>
      </DataTable>
      <InterfaceMetadata device={device} />
    </div>
  );
  const failed = device.result?.interface_part?.status === 'failed';
  return (
    <>
      <div className="chips">
        {[
          ['physical', 'Físicas'],
          ['vlan', 'VLANs'],
          ['vpn', 'VPNs e túneis'],
          ['other', 'Outras'],
        ].map(([value, label]) => (
          <Button
            key={value}
            className={filter === value ? 'on' : ''}
            aria-pressed={filter === value}
            onClick={() => {
              setFilter(value);
            }}
          >
            {label}
          </Button>
        ))}
      </div>
      <DataBlock
        title={`Interfaces · ${
          [
            ['physical', 'Físicas'],
            ['vlan', 'VLANs'],
            ['vpn', 'VPNs e túneis'],
            ['other', 'Outras'],
          ].find(([id]) => id === filter)?.[1]
        }`}
        source="SSH"
        age={
          readingAge(device.result?.interface_part?.observed_at) ||
          stamp(device)
        }
        data={
          rows.length
            ? { state: 'ready', content }
            : failed
              ? {
                  state: 'ready',
                  content: <InterfaceMetadata device={device} />,
                }
              : { state: 'empty', message: 'Nenhuma interface encontrada' }
        }
      />
    </>
  );
}
export function EquipmentReading({
  device,
  section = 'summary',
  before,
  resources,
  traffic,
  statistics,
  status,
}: {
  device: Device;
  focus: boolean;
  section?: 'summary' | 'interfaces';
  separate?: boolean;
  openPPPoE?: () => void;
  before?: ReactNode;
  resources?: ReactNode;
  traffic?: ReactNode;
  statistics?: ReactNode;
  status?: ReadingUpdateStatus;
}) {
  return section === 'summary' ? (
    <Summary
      device={device}
      before={before}
      resources={resources}
      traffic={traffic}
      statistics={statistics}
      status={status}
    />
  ) : (
    <Interfaces device={device} />
  );
}
