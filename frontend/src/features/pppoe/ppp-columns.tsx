import type { PPPEntry, PPPScreen } from '../../platform/wails/ppp-catalog';
import {
  appliedSpeed,
  registrationPlan,
  registrationClient,
} from './pppoe-plan';
import { formatInstantRate } from './live-rate-cache';
import { formatDate } from '../equipment/network-format';
import { formatPPUptime } from '../equipment/pppoe-format';
import { savedSignal } from '../equipment/ap-station-signal-label';
import { FieldValue } from '../../shared/format/field-value';
export const PPP_SESSIONS_FOOTER =
  'OFFLINE fica com os últimos dados enquanto o login tiver cadastro no ' +
  'concentrador, mesmo desativado. Sem cadastro no roteador (só RADIUS), ' +
  'fica 24 h. Sai antes se o login aparecer ONLINE em outro concentrador ' +
  'cadastrado.';

export const PPP_SCREENS: [Exclude<PPPScreen, 'removed'>, string][] = [
  ['sessions', 'Sessões PPPoE'],
  ['servers', 'Servidores PPPoE'],
  ['secrets', 'Cadastros'],
  ['profiles', 'Planos'],
  ['l2tp', 'L2TP Secrets'],
  ['history', 'Histórico'],
];
type Column = { id: string; label: string; optional?: boolean };
const column = (id: string, label: string, optional = false): Column => ({
  id,
  label,
  optional,
});
type BasePPPScreen = Exclude<PPPScreen, 'removed' | 'history'>;
export function pppColumns(screen: PPPScreen, all: boolean): Column[] {
  const key: BasePPPScreen =
    screen === 'removed' || screen === 'history' ? 'secrets' : screen;
  const cols: Record<BasePPPScreen, Column[]> = {
    sessions: [
      column('name', 'Login PPPoE'),
      column('client', 'Cliente', true),
      column('address', 'IP'),
      column('profile', 'Plano'),
      column('download', 'Download'),
      column('upload', 'Upload'),
      column('uptime', 'Conectado há', true),
      column('state', 'Estado'),
      column('signal_ap', 'Sinal no AP'),
      column('signal_cpe', 'Sinal na CPE'),
      column('vlan', 'VLAN', true),
      column('service', 'Serviço', true),
      column('mtu', 'MTU real', true),
      column('linked_device', 'CPE', true),
      column('absent_end', 'Desconectou em', true),
      column('interface', 'Interface', true),
      column('aps', 'AP', true),
      column('caller_id', 'Caller ID', true),
      column('session_id', 'Session ID', true),
      column('duplicates', 'Duplicidade', true),
    ],
    servers: [
      column('name', 'Serviço'),
      column('interface', 'Interface'),
      column('vlan', 'VLAN'),
      column('online', 'Sessões online'),
      column('peak', 'Pico 7 dias', true),
      column('drop', 'Queda'),
      column('aps', 'APs ligados'),
      column('state', 'Estado'),
      column('mtu', 'MTU máx.', true),
      column('mru', 'MRU máx.', true),
      column('mrru', 'MRRU', true),
      column('profile', 'Perfil padrão', true),
      column('authentication', 'Autenticação', true),
    ],
    secrets: [
      column('name', 'Login'),
      column('client', 'Cliente'),
      column('profile', 'Plano'),
      column('registration', 'Cadastro'),
      column('state', 'Sessão'),
      column('last_logged_out', 'Último logout'),
      column('last_disconnect_reason', 'Motivo da última queda'),
      column('last_caller_id', 'Último caller ID', true),
      column('service', 'Serviço', true),
      column('caller_id', 'Caller ID fixo', true),
      column('remote_address', 'Endereço fixo', true),
    ],
    profiles: [
      column('name', 'Plano'),
      column('rate', 'Velocidade'),
      column('registrations', 'Cadastros'),
      column('online', 'Online'),
      column('local_address', 'Endereço local'),
      column('remote_address', 'Endereço remoto'),
      column('only_one', 'Uma sessão por login'),
    ],
    l2tp: [
      column('name', 'Nome'),
      column('profile', 'Perfil'),
      column('local_address', 'Endereço local'),
      column('remote_address', 'Endereço remoto'),
      column('last_logged_out', 'Último logout'),
    ],
  };
  if (!all) return cols[key];
  const before: Record<BasePPPScreen, string> = {
    sessions: 'vlan',
    servers: 'state',
    secrets: 'last_caller_id',
    profiles: 'local_address',
    l2tp: '',
  };
  const at = cols[key].findIndex((c) => c.id === before[key]);
  const index = at < 0 ? cols[key].length : at;
  return [
    ...cols[key].slice(0, index),
    column('concentrator', 'Concentrador'),
    ...cols[key].slice(index),
  ];
}
export function pppValue(e: PPPEntry, key: string): string | number {
  if (key === 'last_logged_out')
    return e.last_logged_out || 'Não informado nesta leitura';
  if (key === 'aps') return e.aps?.join(', ') || '—';
  if (key === 'registration') return registration(e);
  if (e.session) {
    const value = sessionValue(e, key);
    if (value !== undefined) return value;
  }
  if (key === 'state') return entryState(e);
  return catalogValue(e, key);
}

export function pppServerMissingValue(
  e: PPPEntry,
  key: string,
  completeCatalog: boolean,
) {
  if (e.kind !== 'server') return null;
  if (key === 'peak' && e.peak == null)
    return <FieldValue reason="Sem amostra nos últimos 7 dias" />;
  if (key === 'drop' && e.drop == null)
    return <FieldValue reason="Sem amostra para calcular a queda" />;
  if (key === 'vlan' && e.vlan == null && completeCatalog && e.interface)
    return <FieldValue reason="Não se aplica: interface sem VLAN" />;
  return null;
}

function catalogValue(e: PPPEntry, key: string) {
  if (key === 'drop')
    return e.drop === undefined ? '—' : e.drop.toFixed(0) + '%';
  if (e.kind === 'server' && key === 'peak') return e.peak ?? '—';
  const value = e[key as keyof PPPEntry];
  if (typeof value === 'number') return value;
  if (typeof value === 'string') return value || 'Não informado nesta leitura';
  return 'Não informado nesta leitura';
}

function registration(e: PPPEntry) {
  if (e.kind === 'removed' || e.state === 'REMOVED') {
    return e.at
      ? `Removido do roteador · notado em ${formatDate(e.at)}`
      : 'Removido do roteador';
  }
  if (e.disabled === undefined) return 'Não informado nesta leitura';
  return e.disabled ? 'Desativado · autentica pelo RADIUS' : 'Ativo · local';
}
function sessionValue(e: PPPEntry, key: string): string | number | undefined {
  const r = e.session;
  if (!r) return undefined;
  const values: Record<string, () => string | number> = {
    client: () => e.client || registrationClient(r),
    profile: () =>
      r.context?.download_limit && r.context.upload_limit
        ? registrationPlan(r) + ' · ' + appliedSpeed(r.context)
        : registrationPlan(r),
    address: () => r.address,
    mtu: () => r.mtu ?? 'Não informado nesta leitura',
    uptime: () => (r.state === 'OFFLINE' ? '—' : formatPPUptime(r.uptime)),
    download: () =>
      r.state === 'OFFLINE' ? '—' : formatInstantRate(r.download),
    upload: () => (r.state === 'OFFLINE' ? '—' : formatInstantRate(r.upload)),
    session_id: () => r.session_id,
    duplicates: () =>
      r.duplicates > 1 ? 'Com duplicidade' : 'Sem duplicidade',
    caller_id: () => r.caller_id,
    signal_ap: () => savedSignal(r, 'signal_ap') ?? '—',
    signal_cpe: () => savedSignal(r, 'signal_cpe') ?? '—',
    linked_device: () => r.linked_device_name || 'Sem vínculo',
    absent_end: () => (r.absent_end ? formatDate(r.absent_end) : '—'),
  };
  return values[key]?.();
}

function entryState(e: PPPEntry) {
  if (e.kind === 'removed' || e.state === 'REMOVED') return '—';
  if (e.kind === 'server') {
    if (e.invalid || e.disabled) return 'Inválido';
    if (e.invalid === undefined || e.disabled === undefined)
      return 'Não informado nesta leitura';
    return 'Válido';
  }
  if (e.kind === 'secret' && !e.state) return 'Sem sessão vista';
  return e.state || '—';
}
