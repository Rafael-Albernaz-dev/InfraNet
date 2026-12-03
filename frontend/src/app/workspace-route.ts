import type { RouteName } from '../features/access/desktop-model';
import {
  parseSettingsTab,
  type SettingsTab,
} from '../features/access/settings-tabs';
import type { EventsSubPage } from './navigation-controls';

export type ParsedWorkspaceRoute = {
  page: RouteName;
  deviceId?: string;
  aiScope?: string;
  eventsSub?: EventsSubPage;
  settingsTab?: SettingsTab;
  session?: { login: string; device?: string; observation?: string };
};

export function detectSecondaryWindow(): {
  isSecondary: boolean;
  initialRoute: string;
} {
  if (typeof location === 'undefined') {
    return { isSecondary: false, initialRoute: '' };
  }
  const hash = location.hash || '';
  if (hash.startsWith('#win:')) {
    return { isSecondary: true, initialRoute: hash.slice('#win:'.length) };
  }
  return { isSecondary: false, initialRoute: '' };
}

function parseEventsSub(arg: string): EventsSubPage {
  if (arg === 'quedas') return 'drops';
  if (arg === 'logs') return 'logs';
  return 'general';
}

const STATIC_ROUTE_MAP: Record<string, RouteName> = {
  visao: 'overview',
  equipamentos: 'equipment',
  grupos: 'grupos',
  credenciais: 'credentials',
  lixeira: 'lixeira',
  adicionar: 'adicionar',
};

function parseSessionRoute(
  decoded: string,
  query: string,
): ParsedWorkspaceRoute {
  const params = new URLSearchParams(query);
  return {
    page: 'sessao',
    session: {
      login: decoded,
      device: params.get('device') || '',
      observation: params.get('obs') || '',
    },
  };
}

export function parseWorkspaceRoute(raw: string): ParsedWorkspaceRoute {
  const clean = raw.replace(/^#/, '').replace(/^\/+/, '');
  const [path, query = ''] = clean.split('?');
  const [head, arg = ''] = path.split('/');
  const decoded = arg ? decodeURIComponent(arg) : '';
  if (head === 'ficha' && decoded) {
    return { page: 'equipment', deviceId: decoded };
  }
  if (head === 'sessao' && decoded) {
    return parseSessionRoute(decoded, query);
  }
  if (head === 'eventos') {
    return { page: 'events', eventsSub: parseEventsSub(arg) };
  }
  if (head === 'ppp') return { page: 'pppoe' };
  if (head === 'ia') return { page: 'ai', aiScope: decoded || undefined };
  if (head === 'saude') return { page: 'settings', settingsTab: 'saude' };
  if (head === 'config') {
    return { page: 'settings', settingsTab: parseSettingsTab(arg) };
  }
  return { page: STATIC_ROUTE_MAP[head] || 'equipment' };
}

export function formatWorkspaceRoute(p: {
  route: RouteName;
  deviceId?: string;
  eventsSub?: EventsSubPage;
  settingsTab?: SettingsTab;
  sessionLogin?: string;
  sessionDevice?: string;
  sessionObservation?: string;
}): string {
  if (p.sessionLogin) {
    const params = new URLSearchParams();
    if (p.sessionDevice) params.set('device', p.sessionDevice);
    if (p.sessionObservation) params.set('obs', p.sessionObservation);
    const qs = params.toString();
    return `sessao/${encodeURIComponent(p.sessionLogin)}${qs ? '?' + qs : ''}`;
  }
  if (p.route === 'equipment' && p.deviceId) {
    return `ficha/${encodeURIComponent(p.deviceId)}`;
  }
  if (p.route === 'events') {
    if (p.eventsSub === 'drops') return 'eventos/quedas';
    if (p.eventsSub === 'logs') return 'eventos/logs';
    return 'eventos';
  }
  if (p.route === 'saude') return 'config/saude';
  if (p.route === 'settings') {
    return `config/${p.settingsTab || 'conta'}`;
  }
  const map: Partial<Record<RouteName, string>> = {
    overview: 'visao',
    equipment: 'equipamentos',
    grupos: 'grupos',
    credentials: 'credenciais',
    lixeira: 'lixeira',
    adicionar: 'adicionar',
    pppoe: 'ppp/sessoes',
    ai: 'ia',
  };
  return map[p.route] || 'equipamentos';
}

export function workspaceRouteLabel(
  route: string,
  deviceLabels: Record<string, string>,
): string {
  const clean = route.replace(/^#/, '').split('?')[0];
  const [head, arg = ''] = clean.split('/');
  const decoded = arg ? decodeURIComponent(arg) : '';
  if (head === 'ficha') return deviceLabels[decoded] || decoded || 'Ficha';
  if (head === 'sessao') return decoded || 'Sessão PPPoE';
  if (head === 'ppp') return 'PPP · Sessões PPPoE';
  if (head === 'ia') return 'Perguntar à IA';
  if (head === 'eventos') {
    if (arg === 'quedas') return 'Eventos · Quedas PPP';
    if (arg === 'logs') return 'Eventos · Logs';
    return 'Eventos';
  }
  const labels: Record<string, string> = {
    visao: 'Visão geral',
    equipamentos: 'Equipamentos',
    grupos: 'Grupos',
    credenciais: 'Credenciais',
    lixeira: 'Lixeira',
    adicionar: 'Adicionar equipamento',
    saude: 'Saúde da coleta',
    config: 'Configurações',
  };
  return labels[head] || head || 'Equipamentos';
}
