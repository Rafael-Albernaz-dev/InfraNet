import type { APStationSignal, PPRow } from '../../platform/wails/pppoe-types';

export const signalColumns = ['signal_ap', 'signal_cpe'] as const;
export type SignalColumn = (typeof signalColumns)[number];

export function isSignalColumn(key: string): key is SignalColumn {
  return key === 'signal_ap' || key === 'signal_cpe';
}

const savedMaxAge = 15 * 60_000;
const staleSavedTitle = 'Última Registration do AP há mais de 15 min';

function staleSavedSignal(
  signal: APStationSignal | null | undefined,
  now: number,
) {
  return Boolean(signal?.at && now - Date.parse(signal.at) > savedMaxAge);
}

export function savedSignal(row: PPRow, side: SignalColumn) {
  if (
    !row.ap_station ||
    row.state === 'OFFLINE' ||
    staleSavedSignal(row.ap_signal, Date.now())
  )
    return undefined;
  return signalValue(row.ap_signal, side);
}

function signalValue(
  signal: APStationSignal | null | undefined,
  side: SignalColumn,
) {
  return side === 'signal_ap' ? signal?.rx : signal?.tx;
}

const failureReasons: Record<string, string> = {
  AP_REGISTRATION_STATION_MODE: 'Este rádio está em modo estação',
  AP_REGISTRATION_AUTH_FAILED: 'O AP recusou a credencial',
  TRUST_CHANGED: 'A chave SSH do AP mudou',
  AP_REGISTRATION_TIMEOUT: 'O AP não respondeu a tempo',
  REVISION_CONFLICT: 'A configuração do AP mudou',
};
const maxRetainedAge = 30;
function staleSignalTitle(
  code: string,
  at: string | null | undefined,
  now: number,
) {
  const reason = failureReasons[code] || 'O AP não respondeu';
  const age = Math.max(0, Math.floor((now - Date.parse(at || '')) / 1000));
  const blocked = [
    'AP_REGISTRATION_STATION_MODE',
    'AP_REGISTRATION_AUTH_FAILED',
    'TRUST_CHANGED',
    'REVISION_CONFLICT',
  ].includes(code);
  return !(age < maxRetainedAge) || blocked
    ? { expired: true, title: reason }
    : { expired: false, title: reason + ' · última leitura há ' + age + ' s' };
}

function missingSignalTitle(
  signal: APStationSignal | null | undefined,
  side: SignalColumn,
) {
  if (!signal?.at) return 'Sem leitura de clientes do AP';
  if (!signal.seen) return 'O AP não vê este cliente agora';
  return side === 'signal_cpe'
    ? 'O AP não informa o sinal desta CPE'
    : 'O AP não informou o sinal recebido';
}

function unavailableSignalTitle(
  saved: APStationSignal | null | undefined,
  live: APStationSignal | undefined,
  now: number,
) {
  if (live?.code === 'AP_REGISTRATION_STATION_MODE')
    return failureReasons.AP_REGISTRATION_STATION_MODE;
  if (!live?.at && staleSavedSignal(saved, now)) return staleSavedTitle;
}

export function sessionSignalLabel(
  row: Pick<PPRow, 'ap_station' | 'ap_signal' | 'state'>,
  side: SignalColumn,
  live?: APStationSignal,
  now = Date.now(),
) {
  if (!row.ap_station)
    return { text: '—', title: 'CPE não vinculada', unlinked: true };
  if (row.state === 'OFFLINE')
    return { text: '—', title: 'Sessão desconectada' };
  const unavailable = unavailableSignalTitle(row.ap_signal, live, now);
  if (unavailable) return { text: '—', title: unavailable };
  const signal = live?.at ? live : row.ap_signal;
  const code = live?.code;
  const status =
    code && code !== 'OK' ? staleSignalTitle(code, signal?.at, now) : undefined;
  if (status?.expired) return { text: '—', title: status.title };
  const value = signalValue(signal, side);
  return value != null
    ? { text: value + ' dBm', title: status?.title }
    : { text: '—', title: missingSignalTitle(signal, side) };
}
