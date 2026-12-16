import { radioServiceFailure } from './radio-equipment-status';
import { registrationClient, registrationPlan } from '../pppoe/pppoe-plan';
import type { PPRow } from '../../platform/wails/presentation';
import { useEffect, useState } from 'react';
import {
  equipmentDisplayState,
  noAccessState,
} from '../equipment/equipment-access-state';
import { equipmentMessage } from '../equipment/equipment-api';
import { readingAge } from '../equipment/equipment-reading-format';
import type { LinkedSessionTarget } from '../pppoe/linked-session-navigation';
import {
  sessionReconnectNotice,
  sessionsForLogin,
} from '../pppoe/session-by-login';

import { equipmentAPI, pppoeAPI } from '../../platform/wails/presentation';
import type { RadioEquipmentState } from './radio-equipment-state';
import { createEquipmentPage } from './radio-equipment-state';
import type { DataState } from '../../shared/ui/DataBlock';
import { DataBlock } from '../../shared/ui/DataBlock';
import { KeyValues } from '../../shared/ui/KeyValues';
import {
  cpeSessionAddressHint,
  cpeSessionAddressState,
} from './radio-cpe-session-address';
import { RadioCodes } from '../equipment/radio-contract';

type LinkedSessionView = {
  key: string;
  row?: PPRow;
  observation?: string;
  at?: string;
  name?: string;
  error?: string;
  notice?: string;
};
type LinkedSessionContext = {
  key: string;
  profile: string;
  activation: string;
  concentrator: string;
  login: string;
};
function acceptLocalReply(
  r: { code: string; profile_id: string; activation_id: string },
  context: LinkedSessionContext,
) {
  if (
    r.profile_id !== context.profile ||
    r.activation_id !== context.activation
  )
    throw Error('PROFILE_CHANGED');
  if (r.code !== 'OK') throw Error(r.code);
}
async function loadLinkedSession(
  context: LinkedSessionContext,
  previous?: LinkedSessionView,
): Promise<LinkedSessionView | undefined> {
  const { key, profile, activation, concentrator } = context;
  const current = await pppoeAPI.current(profile, activation, concentrator);
  acceptLocalReply(current, context);
  const observation = current.data?.current;
  // The catalog can change independently of the current PPP observation.
  if (observation && previous?.observation === observation.observation_id) {
    const [row] = await sessionsForLogin(context, observation.observation_id);
    return row ? { ...previous, row } : undefined;
  }
  const equipment = await equipmentAPI.get(profile, activation, concentrator);
  acceptLocalReply(equipment, context);
  if (!equipment.data?.device) throw Error('OBSERVATION_UNAVAILABLE');
  const name = equipment.data.device.name;
  if (!observation) return previous || { key, name };
  const matches = await sessionsForLogin(context, observation.observation_id);
  if (!matches.length && previous) return;
  const at = observation.provenance.ended_at;
  return {
    key,
    row: matches[0],
    observation: observation.observation_id,
    at,
    name,
    notice:
      sessionReconnectNotice(previous?.row, matches[0], at) || previous?.notice,
  };
}

function watchLinkedSession(
  context: LinkedSessionContext,
  show: (view: LinkedSessionView) => void,
) {
  let alive = true;
  let pending = false;
  let previous: LinkedSessionView | undefined;
  const read = async () => {
    if (pending) return;
    pending = true;
    try {
      const next = await loadLinkedSession(context, previous);
      if (!alive || !next) return;
      previous = next;
      show(next);
    } catch (error) {
      if (alive && !previous)
        show({
          key: context.key,
          error: error instanceof Error ? error.message : 'SERVICE_UNAVAILABLE',
        });
    } finally {
      pending = false;
    }
  };
  void read();
  const timer = setInterval(() => void read(), 5000);
  return () => {
    alive = false;
    clearInterval(timer);
  };
}

function useLinkedSession(state: RadioEquipmentState) {
  const link = state.radio.view?.link;
  const [refresh, retry] = useState(0);
  const { profile, activation, device } = state;
  const concentrator = link?.concentrator_id;
  const login = link?.login;
  const key = [profile, activation, device.id, concentrator, login].join('|');
  const [view, setView] = useState<LinkedSessionView>();
  useEffect(() => {
    if (concentrator && login) {
      return watchLinkedSession(
        { key, profile, activation, concentrator, login },
        setView,
      );
    }
  }, [key, profile, activation, concentrator, login, refresh]);
  return {
    link,
    view: view?.key === key ? view : undefined,
    retry: () => retry((n) => n + 1),
  };
}

function cpeClientName(row: PPRow) {
  if (row.client || row.catalog_ambiguous || row.catalog_missing)
    return registrationClient(row);
  const status = row.context?.secret_state;
  if (status === 'ambiguous')
    return 'Nome não identificado nos cadastros do roteador';
  return row.catalog_profile || status === 'active' || status === 'disabled'
    ? 'Cadastro sem nome de cliente'
    : 'Nome ainda não confirmado';
}

function LinkedSessionValues({
  state,
  target,
  row,
  name,
  summary = false,
}: {
  state: RadioEquipmentState;
  target: LinkedSessionTarget;
  row: PPRow;
  name?: string;
  summary?: boolean;
}) {
  const addressHint = cpeSessionAddressHint(linkedAddressState(state, row));
  return (
    <KeyValues
      rows={
        [
          [
            summary ? 'Login' : 'Usuário',
            <a
              href="#"
              onClick={(e) => {
                e.preventDefault();
                state.openSession?.({ ...target, enlaceEntry: 'client' });
              }}
            >
              {row.login}
            </a>,
          ],
          ['Cliente', cpeClientName(row)],
          [
            'IP da sessão',
            <>
              {row.address || 'Não informado nesta leitura'}{' '}
              {summary && addressHint && (
                <span className="muted">· {addressHint}</span>
              )}
            </>,
          ],
          ['Plano (ERP)', registrationPlan(row)],
          [
            'Estado',
            <span className={row.state === 'OFFLINE' ? 'st-off' : 'st-on'}>
              {row.state}
            </span>,
          ],
          [
            'Concentrador',
            <a
              href={`#ficha/${target.deviceID}`}
              onClick={(e) => {
                e.preventDefault();
                state.openEquipment?.(target.deviceID);
              }}
            >
              {name}
            </a>,
          ],
        ].filter(([label]) => !summary || label !== 'Concentrador') as [
          string,
          React.ReactNode,
        ][]
      }
    />
  );
}
function linkedAddressState(state: RadioEquipmentState, row: PPRow) {
  const mode =
    state.reading?.network_mode ?? state.device.radio_summary?.network_mode;
  return cpeSessionAddressState(state.device.address, row.address, mode);
}

function incompatibleLinkedSession(
  address: string,
  row: PPRow,
  retry: () => void,
): DataState {
  return {
    state: 'failed',
    reason: `Vínculo incompatível. A sessão usa ${row.address} e o cadastro desta CPE usa ${address}.`,
    technical: RadioCodes.CPE_LINK_MISMATCH,
    retry,
  };
}

function localSessionData(
  state: RadioEquipmentState,
  projection: ReturnType<typeof useLinkedSession>,
  summary = false,
): DataState {
  const { link, view, retry } = projection;
  if (state.loading) return { state: 'loading' };
  if (!link) return { state: 'empty', message: 'Sem vínculo' };
  if (view?.error)
    return {
      state: 'failed',
      reason: equipmentMessage(view.error),
      technical: view.error,
      retry,
    };
  if (!view) return { state: 'loading' };
  if (!view.observation) return { state: 'unread', action: retry };
  if (!view.row) return { state: 'empty', message: 'Sem vínculo' };
  if (linkedAddressState(state, view.row) === 'mismatch')
    return incompatibleLinkedSession(state.device.address, view.row, retry);
  const target: LinkedSessionTarget = {
    deviceID: link.concentrator_id,
    observation: view.observation,
    row: view.row.row_id,
    login: link.login,
  };
  return {
    state: 'ready',
    content: (
      <LinkedSessionValues
        state={state}
        target={target}
        row={view.row}
        name={view.name}
        summary={summary}
      />
    ),
  };
}
export function RadioCPEClient({
  state,
  summary = false,
}: {
  state: RadioEquipmentState;
  summary?: boolean;
}) {
  const projection = useLinkedSession(state);
  const view = projection.view;
  const data = radioCPEClientData(state, projection, summary);
  return (
    <>
      {view?.notice && (
        <p className="note" role="status">
          {view.notice}
        </p>
      )}
      <DataBlock
        title={summary ? 'PPPoE' : 'Sessão PPPoE vinculada'}
        source={view?.name ? `SSH (${view.name})` : 'cadastro local'}
        age={readingAge(view?.at)}
        data={data}
      />
    </>
  );
}

function radioCPEClientData(
  state: RadioEquipmentState,
  projection: ReturnType<typeof useLinkedSession>,
  summary: boolean,
) {
  const data = localSessionData(state, projection, summary);
  if (summary && radioServiceFailure(state)) return data;
  if (
    state.radio.error &&
    !(
      data.state === 'failed' && data.technical === RadioCodes.CPE_LINK_MISMATCH
    ) &&
    (!summary || equipmentDisplayState(state.device) !== noAccessState)
  )
    return {
      state: 'failed',
      reason: state.radio.error,
      technical: state.radio.view?.job?.code || 'Falha ao abrir vínculo local',
      previous: data.state === 'ready' ? data.content : undefined,
      retry: () => void createEquipmentPage(state)(0, true),
    } satisfies DataState;
  return data;
}
