import type { RadioClient } from '../equipment/radio-api';
import type { KeyboardEvent, ReactNode } from 'react';
import { formatMetric } from '../equipment/network-format';
import { radioMetric, radioRatePair } from './radio-table-format';
import { Button } from '../../shared/ui/Button';
import { FieldValue } from '../../shared/format/field-value';
export function RadioClientRow({
  client,
  name,
  open,
  openClient,
  cpeName,
  cpeRefused,
  bind,
}: {
  client: RadioClient;
  name: string;
  open?: (id: string) => void;
  openClient?: () => void;
  cpeName?: string;
  cpeRefused?: boolean;
  bind?: ReactNode;
}) {
  const navigate = () => {
    if (client.cpe_id && open) open(client.cpe_id);
    else openClient?.();
  };
  return (
    <tr
      className="click"
      data-link={client.cpe_id ? 'linked' : 'unlinked'}
      tabIndex={0}
      onClick={navigate}
      onKeyDown={(event) => activateRadioRow(event, navigate)}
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
        {renderClientRowName({ client, name, navigate })}
      </td>
      <td data-value={cpeName}>
        <CPECell
          client={client}
          linked={Boolean(client.cpe_id && open)}
          name={cpeName}
          navigate={navigate}
        />
        {cpeRefused && <span className="st-aviso"> · sem acesso</span>}
        {bind && <> {bind}</>}
      </td>
      <td data-value={client.cpe_model || ''}>
        <FieldValue
          value={client.cpe_model}
          reason={client.cpe_id ? undefined : 'Sem CPE vinculada'}
        />
      </td>
      {renderClientMetric(client, 'signal')}
      {renderClientMetric(client, 'ccq', 'ccq_tx')}
      <td data-value={radioMetric(client.metrics, 'rate_tx')?.value ?? ''}>
        {radioRatePair(client.metrics)}
      </td>
      <td>{client.wireless_uptime || 'Não informado nesta leitura'}</td>
      <td>{client.last_ip || client.session?.address || '—'}</td>
      <td>{client.mac}</td>
      <td>{client.name || 'Não informado nesta leitura'}</td>
    </tr>
  );
}

function activateRadioRow(
  event: KeyboardEvent<HTMLTableRowElement>,
  navigate: () => void,
) {
  if (
    event.target !== event.currentTarget ||
    !['Enter', ' '].includes(event.key)
  )
    return;
  event.preventDefault();
  navigate();
}

function renderClientRowName({
  client,
  name,
  navigate,
}: {
  client: RadioClient;
  name: string;
  navigate: () => void;
}) {
  return (
    <>
      <Button
        aria-label={name}
        className={client.login ? 'link-control' : 'link-control muted'}
        onClick={(event) => {
          event.stopPropagation();
          navigate();
        }}
      >
        {client.login || name}
      </Button>
      {client.login && client.session?.client && (
        <span className="muted"> · {client.session.client}</span>
      )}
    </>
  );
}

function CPECell({
  client,
  linked,
  name,
  navigate,
}: {
  client: RadioClient;
  linked: boolean;
  name?: string;
  navigate: () => void;
}) {
  if (!linked)
    return client.creating ? (
      <span className="spin">Criando a CPE…</span>
    ) : (
      <span className="muted">Sem vínculo</span>
    );
  return (
    <a
      href={'#ficha/' + encodeURIComponent(client.cpe_id || '')}
      className="link-control"
      onClick={(event) => {
        event.preventDefault();
        event.stopPropagation();
        navigate();
      }}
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
