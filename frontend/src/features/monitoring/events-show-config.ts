import type { TableShowConfig } from '../../shared/ui/table-model';

const EVENTS_SHOW_GROUPS: Record<string, Set<string>> = {
  quedas: new Set([
    'OFFLINE',
    'MASS_OUTAGE',
    'BURST',
    'CLIENT_FLAPPING',
    'VPN_DOWN',
    'PPP_SESSION',
    'EDGE_NO_RESPONSE',
    'WIRELESS_DROP',
    'AP_CLIENTS_LOST',
    'SECTOR_EMPTY',
    'NO_NETWORK',
  ]),
  saude: new Set([
    'ANOMALY',
    'CPU_HIGH',
    'LATENCY_HIGH',
    'PACKET_LOSS',
    'PORT_FLAPPING',
    'PORT_COLLISION',
    'PORT_DOWN',
    'PORT_UP',
    'PORT_SPEED',
    'PORT_CHANGE',
    'PORT',
    'READ_FAILING',
    'COLLECTION_GAP',
    'LOG_GAP',
    'NO_EDGE_ACCESS',
    'GATEWAY_NO_RESPONSE',
    'RADIUS_FALLBACK',
  ]),
  clientes: new Set(['AP_CHANGED', 'AP_FULL', 'WALLET_REMOVED']),
  acessos: new Set([
    'DEVICE_ACCESS',
    'TERMINAL_ACTIVITY',
    'LOGIN_FAILURE',
    'PPP_AUTH_REFUSED',
  ]),
  mudancas: new Set([
    'CONFIG_CHANGE',
    'CONFIG_CHANGED',
    'POWER_REBOOT',
    'REBOOT',
    'FIRMWARE',
    'IDENTITY',
    'MODEL',
  ]),
};

/**
 * Returns the "Mostrar" filter config for Eventos gerais or ficha › Log › Histórico.
 */
export function eventsShowConfig(key: string): TableShowConfig {
  return {
    key,
    density: 'compact',
    items: [
      {
        id: 'quedas',
        label: 'Quedas e voltas',
        defaultShown: true,
        matches: (r) =>
          EVENTS_SHOW_GROUPS.quedas.has(String(r.props['data-kind'] || '')),
      },
      {
        id: 'saude',
        label: 'Saúde e anomalias',
        defaultShown: true,
        matches: (r) =>
          EVENTS_SHOW_GROUPS.saude.has(String(r.props['data-kind'] || '')),
      },
      {
        id: 'clientes',
        label: 'Clientes',
        defaultShown: true,
        matches: (r) =>
          EVENTS_SHOW_GROUPS.clientes.has(String(r.props['data-kind'] || '')),
      },
      {
        id: 'acessos',
        label: 'Acessos e terminal',
        defaultShown: true,
        matches: (r) =>
          EVENTS_SHOW_GROUPS.acessos.has(String(r.props['data-kind'] || '')),
      },
      {
        id: 'mudancas',
        label: 'Mudanças e reinícios',
        defaultShown: true,
        matches: (r) =>
          EVENTS_SHOW_GROUPS.mudancas.has(String(r.props['data-kind'] || '')),
      },
      {
        id: 'outros',
        label: 'Outros',
        defaultShown: true,
        matches: (r) => {
          const k = String(r.props['data-kind'] || '');
          return !Object.values(EVENTS_SHOW_GROUPS).some((set) => set.has(k));
        },
      },
    ],
  };
}
