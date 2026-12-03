import type { PPRow } from '../../platform/wails/presentation';
import type { useAPClientSession } from './use-ap-client-session';
import type { Device } from '../equipment/equipment-api';
import type { RadioClient } from '../equipment/radio-api';
import type { ClientContext } from './radio-ap-client';
import { formatAge } from '../equipment/network-format';
import { formatPPUptime } from '../equipment/pppoe-format';
import { formatInstantRate } from '../pppoe/live-rate-cache';
import { Button } from '../../shared/ui/Button';
import { DataBlock } from '../../shared/ui/DataBlock';
import { KeyValues } from '../../shared/ui/KeyValues';

const missing = 'Não informado nesta leitura';
export function APClientSession({
  client,
  state,
  concentrator,
  detail,
}: {
  client: RadioClient;
  state: ClientContext;
  concentrator?: Device;
  detail: ReturnType<typeof useAPClientSession>;
}) {
  const session = client.session;
  const row = detail?.row;
  if (!session)
    return (
      <DataBlock
        title="Sessão PPPoE"
        source="Cadastro local"
        data={{ state: 'empty', message: 'Login não achado' }}
      />
    );
  const open = () =>
    state.openSession?.({
      deviceID: session.concentrator_id,
      observation: session.observation_id,
      row: session.row_id,
      login: client.login,
      enlaceEntry: 'client',
    });

  return (
    <DataBlock
      title="Sessão PPPoE"
      source={concentrator ? `SSH (${concentrator.name})` : 'SSH'}
      age={detail?.at ? formatAge(detail.at) : undefined}
      data={{
        state: 'ready',
        content: (
          <>
            <KeyValues
              rows={APSessionFields({ client, state, row, open, concentrator })}
            />
            <Button
              className="link-control"
              onClick={open}
              disabled={!state.openSession}
            >
              Abrir a sessão
            </Button>
          </>
        ),
      }}
    />
  );
}

export function APClientTrafficSummary({
  detail,
  concentrator,
  showTraffic,
}: {
  detail: ReturnType<typeof useAPClientSession>;
  concentrator?: Device;
  showTraffic: () => void;
}) {
  return (
    <DataBlock
      title="Tráfego ao vivo"
      source={concentrator ? `SSH (${concentrator.name})` : 'Registration'}
      age={concentrator ? 'a cada 5 s' : undefined}
      data={{
        state: 'ready',
        content: (
          <>
            <KeyValues
              rows={[
                [
                  'Download',
                  detail?.row?.download
                    ? `↓ ${formatInstantRate(detail.row.download)}`
                    : missing,
                ],
                [
                  'Upload',
                  detail?.row?.upload
                    ? `↑ ${formatInstantRate(detail.row.upload)}`
                    : missing,
                ],
              ]}
            />
            <Button className="link-control" onClick={showTraffic}>
              Ver gráfico
            </Button>
          </>
        ),
      }}
    />
  );
}

function APSessionFields({
  client,
  state,
  row,
  open,
  concentrator,
}: {
  client: RadioClient;
  state: ClientContext;
  row?: PPRow;
  open: () => void;
  concentrator?: Device;
}): [string, React.ReactNode][] {
  return [
    [
      'Login',
      <a
        href={'#sessao/' + encodeURIComponent(client.login || '')}
        onClick={(event) => {
          event.preventDefault();
          open();
        }}
      >
        {client.login || missing}
      </a>,
    ],
    ...readSessionFields(client, row),
    [
      'Concentrador',
      concentrator ? (
        <APSessionEquipmentLink
          id={concentrator.id}
          name={concentrator.name}
          state={state}
        />
      ) : (
        missing
      ),
    ],
  ];
}

function readSessionFields(
  client: RadioClient,
  row?: PPRow,
): [string, React.ReactNode][] {
  const session = client.session;
  return [
    ['Cliente', session?.client || missing],
    ['Estado', sessionStateLabel(row?.state)],
    ['IP', session?.address || missing],
    ['Plano', row?.context?.profile || missing],
    ['Conectado há', row?.uptime ? formatPPUptime(row.uptime) : missing],
    [
      'Caller-id',
      <>
        {row?.caller_id || client.mac} ·{' '}
        <span className="st-on">confere com o MAC no AP</span>
      </>,
    ],
  ];
}

function APSessionEquipmentLink({
  id,
  name,
  state,
}: {
  id: string;
  name: string;
  state: ClientContext;
}) {
  return (
    <a
      href={'#ficha/' + encodeURIComponent(id)}
      onClick={(event) => {
        event.preventDefault();
        state.openEquipment?.(id);
      }}
    >
      {name}
    </a>
  );
}

function sessionStateLabel(state?: string) {
  return state === 'ONLINE' ? (
    <span className="st-on">ONLINE</span>
  ) : (
    state || missing
  );
}
