import { APStationNotice } from './ap-operating-notices';
import { AP_REGISTRATION_INTERVAL_SECONDS } from './automatic-tab-refresh';
import { cloneElement, useContext, useState } from 'react';
import { formatMetric } from '../equipment/network-format';
import type { RadioClient, RadioReading } from '../equipment/radio-api';
import { RadioClientRow } from './radio-client-row';
import type { RadioEquipmentState } from './radio-equipment-state';
import { radioClientName, radioMetric } from './radio-table-format';
import { RadioAPClient } from './radio-ap-client';
import { DataTable } from '../../shared/ui/DataTable';
import { TablePreferences } from '../../shared/ui/table-preferences';
import type { TableFilter } from '../../shared/ui/table-model';
import { APClientRoute } from './ap-client-route';
import { cpeBindTarget } from './cpe-bind-target';
import { BindCPE } from './cpe-bind-dialog';
import { RadioCodes } from '../equipment/radio-contract';
import {
  apClientDefaultColumns,
  apClientTableId,
  cpeModelColumn,
  useAPClientTablePreferences,
} from './ap-client-table-preference';
type Ready = RadioEquipmentState & { reading: RadioReading };
export function RadioClients({ state }: { state: Ready }) {
  const [selected, setSelected] = useState<RadioClient>();
  const openClient = useContext(APClientRoute);
  if (state.reading.perspective === 'CPE')
    return <APStationNotice reading={state.reading} />;
  if (selected) {
    const latest = state.reading.clients.find(
      (client) =>
        client.mac === selected.mac && client.interface === selected.interface,
    );
    return (
      <RadioAPClient
        client={latest || selected}
        state={state}
        back={() => setSelected(undefined)}
      />
    );
  }
  if (!state.reading.clients.length) return <p>Nenhum cliente encontrado</p>;
  const clients = state.reading.clients;
  const select = (client: RadioClient) => {
    if (openClient) {
      openClient({
        ap: state.device.id,
        mac: client.mac,
        interface: client.interface,
        observed: client,
      });
    } else setSelected(client);
  };
  const linked = clients.filter((client) => client.cpe_id).length;
  const creating = clients.filter(
    (client) => !client.cpe_id && client.creating,
  ).length;
  const unlinked = clients.length - linked - creating;
  return (
    <>
      <p>
        {clients.length} clientes · <b>{linked}</b> com CPE vinculada
        {creating > 0 && (
          <>
            {' '}
            · <b>{creating}</b> criando
          </>
        )}{' '}
        · <b>{unlinked}</b> sem vínculo. Clique no cliente: abre a ficha da
        sessão PPPoE (Resumo, Tráfego, Enlace, Histórico). A CPE abre pela
        coluna CPE. Sem login, abre o cliente visto pelo AP.
      </p>
      <RadioClientTable clients={clients} state={state} select={select} />
      <p className="muted">
        Com a aba aberta, a cada {AP_REGISTRATION_INTERVAL_SECONDS} s, como a
        Registration do WinBox. Em fundo, a cada 10 min, um AP por vez, para o
        vínculo pelo MAC sair sem ninguém abrir esta aba. "Criando a CPE…"
        aparece enquanto o app entra na antena; a linha troca para a CPE sem
        sair da aba. SNR, ruído, distância e bytes ficam em Colunas (antes
        ficavam em "Detalhes da leitura"). "Login não achado": o MAC não aparece
        como caller-id em nenhum concentrador (CPE em bridge ou sem PPPoE).
      </p>
    </>
  );
}

const linkFilter: TableFilter = {
  id: 'vinculo',
  label: 'Vínculo',
  options: [
    { value: 'linked', label: 'Com CPE' },
    { value: 'creating', label: 'Criando' },
    { value: 'unlinked', label: 'Sem vínculo' },
  ],
  matches: (row, value) => row.props['data-link'] === value,
};
function RadioClientTable({
  clients,
  state,
  select,
}: {
  clients: RadioClient[];
  state: Ready;
  select: (client: RadioClient) => void;
}) {
  const preferences = useAPClientTablePreferences();
  return (
    <TablePreferences.Provider value={preferences}>
      <DataTable
        tableId={apClientTableId}
        className="radio-clients-table"
        defaultColumns={apClientDefaultColumns}
        filters={[linkFilter]}
      >
        <thead>
          <tr>
            <th>Cliente</th>
            <th>CPE</th>
            <th data-column="column-2">Sinal (TX/RX)</th>
            <th data-column="column-3">CCQ</th>
            <th data-column="column-4">Taxas (TX/RX)</th>
            <th data-column="column-5">Conectado há</th>
            <th data-column="column-6">Último IP</th>
            <th data-column="column-7">MAC</th>
            <th data-column="snr">SNR</th>
            <th data-column="noise">Ruído</th>
            <th data-column="distance">Distância</th>
            <th data-column="bytes">Bytes (TX/RX)</th>
            <th data-column="column-8">Nome do rádio</th>
            <th data-column={cpeModelColumn}>Modelo da CPE</th>
          </tr>
        </thead>
        <tbody>
          {clients.map((client) => {
            const cpe = state.devices?.find(
              (device) => device.id === client.cpe_id,
            );
            const openSession =
              client.login &&
              client.session?.concentrator_id &&
              state.openSession
                ? () =>
                    state.openSession!({
                      deviceID: client.session!.concentrator_id,
                      observation: client.session!.observation_id || '',
                      row: client.session!.row_id || '',
                      login: client.login!,
                      enlaceEntry: 'access-point',
                    })
                : undefined;
            return cloneElement(
              RadioClientRow({
                client,
                name: radioClientName(client),
                open: state.openEquipment,
                cpe,
                cpeName: cpe?.name,
                cpeRefused:
                  cpe?.last_attempt?.code === RadioCodes.REMOTE_AUTH_FAILED,
                openClient: () => select(client),
                openSession,
                bind: clientBindButton(client, state),
              }),
              { key: client.interface + '|' + client.mac },
            );
          })}
        </tbody>
      </DataTable>
    </TablePreferences.Provider>
  );
}

function clientBindButton(client: RadioClient, state: Ready) {
  if (!state.openEquipment || client.cpe_id || client.creating) return;
  const target = cpeBindTarget(client, state.device.id, state.device.name);
  return (
    <BindCPE
      target={target}
      compact
      profile={state.profile}
      activation={state.activation}
      openEquipment={state.openEquipment}
      blocked={state.blocked}
    />
  );
}
export function RadioInterfaces({ state }: { state: Ready }) {
  return (
    <DataTable tableId="radio-tables-2">
      <thead>
        <tr>
          <th>Interface</th>
          <th>BSSID</th>
          <th>Canal</th>
          <th>Largura</th>
          <th>Ruído</th>
        </tr>
      </thead>
      <tbody>
        {state.reading.interfaces.map((iface) => (
          <tr key={iface.name}>
            <td>
              {iface.name}
              {iface.master && ` (AP virtual de ${iface.master})`}
            </td>
            <td>{iface.bssid}</td>
            <td>{iface.channel || 'Não informado nesta leitura'}</td>
            <td>{iface.configured_width || 'Não informado nesta leitura'}</td>
            <td data-value={radioMetric(iface.metrics, 'noise')?.value ?? ''}>
              {radioMetric(iface.metrics, 'noise')
                ? formatMetric(
                    radioMetric(iface.metrics, 'noise')!.value,
                    'dBm',
                  )
                : 'Não informado nesta leitura'}
            </td>
          </tr>
        ))}
      </tbody>
    </DataTable>
  );
}
