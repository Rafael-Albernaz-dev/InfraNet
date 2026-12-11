import { pppoeAPI, type PPRow } from '../../platform/wails/presentation';
import { FRESH_QUERY } from './pppoe-context-actions';
import { isTransientRead } from '../../shared/read-retry';

export type SessionLookup = {
  profile: string;
  activation: string;
  concentrator: string;
  login: string;
};

export function sessionReconnectNotice(
  previous: PPRow | undefined,
  current: PPRow | undefined,
  at: string | undefined,
) {
  if (!previous || current?.state !== 'ONLINE' || !at) return;
  if (
    previous.state === current.state &&
    previous.address === current.address &&
    previous.session_id === current.session_id
  )
    return;
  const time = new Date(at);
  if (Number.isNaN(time.getTime())) return;
  const clock = new Intl.DateTimeFormat('pt-BR', {
    hour: '2-digit',
    minute: '2-digit',
  }).format(time);
  return `${current.login} reconectou às ${clock} · IP ${previous.address} → ${current.address}`;
}

export async function sessionsForLogin(
  context: SessionLookup,
  observation: string,
  accept = () => true,
) {
  const { profile, activation, concentrator, login } = context;
  const matches: PPRow[] = [];
  const seen = new Set<string>();
  let cursor = '';
  do {
    if (seen.has(cursor)) throw Error('CURSOR_INVALID');
    seen.add(cursor);
    const result = await pppoeAPI.list(
      profile,
      activation,
      concentrator,
      observation,
      { ...FRESH_QUERY(), search: login },
      cursor,
    );
    if (!accept()) return [];
    checkLookupReply(result, context);
    matches.push(
      ...(result.data?.rows || []).filter((row) => row.login === login),
    );
    if (matches.length > 1 || (matches[0]?.duplicates || 0) > 1)
      throw Error('Vínculo ambíguo; confira as Sessões do concentrador.');
    cursor = result.data?.next_cursor || '';
  } while (cursor);
  return matches;
}

function checkLookupReply(
  result: Awaited<ReturnType<typeof pppoeAPI.list>>,
  { profile, activation }: SessionLookup,
) {
  if (isTransientRead(result.code)) throw Error(result.code);
  if (result.profile_id !== profile || result.activation_id !== activation)
    throw Error('PROFILE_CHANGED');
  if (result.code !== 'OK') throw Error(result.code);
}
