import type { Device } from '../equipment/equipment-api';
import type { RadioClient } from '../equipment/radio-api';
import type { MouseEvent, ReactNode } from 'react';
import { formatMetric, formatVolume } from '../equipment/network-format';
import { formatPPUptime } from '../equipment/pppoe-format';
import { radioMetric, radioRatePair } from './radio-table-format';
import { FieldValue } from '../../shared/format/field-value';
import {
  deviceRoute,
  sessionRoute,
  useWorkspace,
  type WorkspaceActions,
} from '../../shared/workspace-context';

function clientLinkState(client: RadioClient): string {
  if (client.cpe_id) return 'linked';
  if (client.creating) return 'creating';
  return 'unlinked';
}

function onClientClick(
  e: MouseEvent<HTMLTableRowElement>,
  client: RadioClient,
  label: string,
  openRow: () => void,
  ws?: WorkspaceActions,
) {
  if ((e.ctrlKey || e.metaKey) && ws) {
    if (client.login) {
      ws.openInNewTab(sessionRoute(client.login), client.login);
      return;
    }
    if (client.cpe_id) {
      ws.openInNewTab(deviceRoute(client.cpe_id), label);
      return;
    }
  }
  openRow();
}

function openCPEMenu(
  e: MouseEvent,
  client: RadioClient,
  cpe: Device | undefined,
  cpeName: string | undefined,
  ws?: WorkspaceActions,
) {
  if (!ws || !client.cpe_id) return;
  e.preventDefault();
  e.stopPropagation();
  ws.openDeviceContextMenu(
    {
      id: client.cpe_id,
      name: cpe?.name || cpeName || client.cpe_id,
      address: cpe?.address || client.last_ip || '',
      revision: cpe?.revision ?? 0,
      active: cpe?.active ?? true,
      note: cpe?.note,
      inMaintenance: false,
    },
    e.clientX,
    e.clientY,
  );
}

function onClientContextMenu(
  e: MouseEvent<HTMLTableRowElement>,
  client: RadioClient,
  cpe: Device | undefined,
  cpeName: string | undefined,
  ws?: WorkspaceActions,
) {
  if (!ws) return;
  if (!client.login) {
    if (client.cpe_id) openCPEMenu(e, client, cpe, cpeName, ws);
    return;
  }
  e.preventDefault();
  ws.openSessionContextMenu(
    {
      login: client.login,
      ip: client.last_ip || client.session?.address || '',
      concentratorId: client.session?.concentrator_id || '',
      observationId: client.session?.observation_id || '',
      cpeId: client.cpe_id || undefined,
      online: Boolean(client.session),
    },
    e.clientX,
    e.clientY,
  );
}

export function RadioClientRow({
  client,
  name,
  open,
  openClient,
  openSession,
  cpe,
  cpeName,
  cpeRefused,
  bind,
}: {
  client: RadioClient;
  name: string;
  open?: (id: string) => void;
  openClient?: () => void;
  openSession?: () => void;
  cpe?: Device;
  cpeName?: string;
  cpeRefused?: boolean;
  bind?: ReactNode;
}) {
  const ws = useWorkspace();
  const openRow = () => {
    if (client.login && openSession) openSession();
    else openClient?.();
  };
  const openCPE = () => {
    if (client.cpe_id && open) open(client.cpe_id);
  };
  const linkState = clientLinkState(client);
  return (
    <tr
      className="click"
      data-link={linkState}
      tabIndex={0}
      onClick={(e) => onClientClick(e, client, cpeName || name, openRow, ws)}
      onContextMenu={(e) => onClientContextMenu(e, client, cpe, cpeName, ws)}
    >
      <td
        data-value={name}
        aria-label={name}
        title={
          client.cpe_id
            ? 'Vínculo confirmado por MAC, interface e BSSID'
            : 'Nome observado; sem vínculo confirmado'
        }
      >
        {renderClientRowName({ client, name, openRow })}
      </td>
      <td data-value={cpeName}>
        <CPECell
          client={client}
          linked={Boolean(client.cpe_id && open)}
          cpe={cpe}
          name={cpeName}
          openCPE={openCPE}
          ws={ws}
        />
        {cpeRefused && <span className="st-aviso"> · sem acesso</span>}
        {bind && <> {bind}</>}
      </td>
      {renderClientMetric(client, 'signal')}
      {renderClientMetric(client, 'ccq', 'ccq_tx')}
      <td data-value={radioMetric(client.metrics, 'rate_tx')?.value ?? ''}>
        {radioRatePair(client.metrics)}
      </td>
      <td>{formatPPUptime(client.wireless_uptime)}</td>
      <td>
        <FieldValue
          value={client.last_ip || client.session?.address}
          reason="Sem sessão PPPoE com este MAC"
        />
      </td>
      <td>{client.mac}</td>
      {renderClientMetric(client, 'snr')}
      {renderClientMetric(client, 'noise')}
      {renderClientMetric(client, 'distance')}
      <td>{clientBytesPair(client)}</td>
      <td>{client.name || 'Não informado nesta leitura'}</td>
      <td data-value={client.cpe_model || ''}>
        <FieldValue
          value={client.cpe_model}
          reason={client.cpe_id ? undefined : 'Sem CPE vinculada'}
        />
      </td>
    </tr>
  );
}

function clientBytesPair(client: RadioClient): string {
  if (client.counters?.bytes) return client.counters.bytes;
  const tx = radioMetric(client.metrics, 'bytes_tx');
  const rx = radioMetric(client.metrics, 'bytes_rx');
  if (!tx || !rx) return 'Não informado nesta leitura';
  return `${formatVolume(tx.value)} / ${formatVolume(rx.value)}`;
}

function renderClientRowName({
  client,
  name,
  openRow,
}: {
  client: RadioClient;
  name: string;
  openRow: () => void;
}) {
  const href = client.login
    ? '#sessao/' + encodeURIComponent(client.login)
    : '#cliente-ap/' + encodeURIComponent(client.mac);
  return (
    <>
      <a
        href={href}
        aria-label={name}
        className={client.login ? 'link-control' : 'link-control muted'}
        onClick={(event) => {
          event.preventDefault();
          event.stopPropagation();
          openRow();
        }}
      >
        {client.login || <span className="muted">{name}</span>}
      </a>
      {client.login && client.session?.client && (
        <span className="muted"> · {client.session.client}</span>
      )}
    </>
  );
}

function CPECell({
  client,
  linked,
  cpe,
  name,
  openCPE,
  ws,
}: {
  client: RadioClient;
  linked: boolean;
  cpe?: Device;
  name?: string;
  openCPE: () => void;
  ws?: WorkspaceActions;
}) {
  if (!linked) {
    if (client.creating) {
      const stage = client.creating_stage || 2;
      return (
        <>
          <span className="spin">Criando a CPE…</span>{' '}
          <span className="muted">· pelo MAC, etapa {stage} de 4</span>
        </>
      );
    }
    return <span className="muted">Sem vínculo</span>;
  }
  return (
    <a
      href={'#ficha/' + encodeURIComponent(client.cpe_id || '')}
      className="link-control"
      onClick={(event) => {
        event.preventDefault();
        event.stopPropagation();
        if ((event.ctrlKey || event.metaKey) && ws && client.cpe_id) {
          ws.openInNewTab(deviceRoute(client.cpe_id), name || client.cpe_id);
          return;
        }
        openCPE();
      }}
      onContextMenu={(event) => openCPEMenu(event, client, cpe, name, ws)}
    >
      {name || client.cpe_id || 'Abrir CPE'}
    </a>
  );
}

function renderClientMetric(client: RadioClient, name: string, fallback = '') {
  const metric =
    radioMetric(client.metrics, name) || radioMetric(client.metrics, fallback);
  return (
    <td data-value={metric?.value ?? ''}>
      {metric
        ? formatMetric(metric.value, metric.unit)
        : 'Não informado nesta leitura'}
    </td>
  );
}
