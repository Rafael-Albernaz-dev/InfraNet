import { eventRoute, type EventDestination } from '../shared/event-navigation';
import type { RouteName } from '../features/access/desktop-model';
import {
  parseSettingsTab,
  type SettingsTab,
} from '../features/access/settings-tabs';
import type { PPPScreen } from '../platform/wails/ppp-catalog';
import type { EventsSubPage, SessionDetailTab } from './navigation-controls';

export type PPPMenuScreen = Exclude<PPPScreen, 'removed' | 'history'>;

export type ParsedWorkspaceRoute = {
  page: RouteName;
  deviceId?: string;
  sheetTab?: string;
  sheetSubTab?: string;
  aiScope?: string;
  eventsSub?: EventsSubPage;
  eventTarget?: EventDestination;
  settingsTab?: SettingsTab;
  pppScreen?: PPPMenuScreen;
  session?: {
    login: string;
    device?: string;
    observation?: string;
    tab?: SessionDetailTab;
  };
};

export type SecondaryWindow = { isSecondary: boolean; initialRoute: string };

export function detectSecondaryWindow(): SecondaryWindow {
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

const PPP_SLUG_TO_SCREEN: Record<string, PPPMenuScreen> = {
  sessoes: 'sessions',
  sessions: 'sessions',
  servidores: 'servers',
  servers: 'servers',
  cadastros: 'secrets',
  secrets: 'secrets',
  planos: 'profiles',
  profiles: 'profiles',
  l2tp: 'l2tp',
};

const PPP_SCREEN_TO_SLUG: Record<PPPMenuScreen, string> = {
  sessions: 'sessoes',
  servers: 'servidores',
  secrets: 'cadastros',
  profiles: 'planos',
  l2tp: 'l2tp',
};

const PPP_SCREEN_LABELS: Record<PPPMenuScreen, string> = {
  sessions: 'PPP · Sessões PPPoE',
  servers: 'PPP · Servidores PPPoE',
  secrets: 'PPP · Cadastros',
  profiles: 'PPP · Planos',
  l2tp: 'PPP · L2TP Secrets',
};

const SESSION_TAB_FROM_ARG: Record<string, SessionDetailTab> = {
  Resumo: 'information',
  information: 'information',
  Tráfego: 'traffic',
  traffic: 'traffic',
  Enlace: 'link',
  link: 'link',
  Histórico: 'history',
  history: 'history',
};

const SESSION_TAB_LABELS: Record<SessionDetailTab, string> = {
  information: 'Resumo',
  traffic: 'Tráfego',
  link: 'Enlace',
  history: 'Histórico',
};

export function sessionTabLabel(tab?: string): string {
  if (!tab) return 'Resumo';
  const mapped = SESSION_TAB_FROM_ARG[tab];
  return mapped ? SESSION_TAB_LABELS[mapped] : tab;
}

const STATIC_ROUTE_MAP: Record<string, RouteName> = {
  empresas: 'companies',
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
  const rawTab = params.get('aba') || '';
  return {
    page: 'sessao',
    session: {
      login: decoded,
      device: params.get('device') || '',
      observation: params.get('obs') || '',
      tab: SESSION_TAB_FROM_ARG[rawTab] || undefined,
    },
  };
}

function parseSheetRoute(decoded: string, query: string): ParsedWorkspaceRoute {
  const params = new URLSearchParams(query);
  const id = params.get('evento');
  return {
    page: 'equipment',
    deviceId: decoded,
    sheetTab: params.get('aba') || undefined,
    sheetSubTab: params.get('sub') || undefined,
    eventTarget: id
      ? {
          id,
          label: params.get('titulo') || 'Evento',
          log: true,
          deviceId: decoded,
        }
      : undefined,
  };
}

type HeadParser = (
  arg: string,
  decoded: string,
  query: string,
) => ParsedWorkspaceRoute;

function parseEventRoute(arg: string, query: string): ParsedWorkspaceRoute {
  const params = new URLSearchParams(query);
  const id = params.get('id');
  const eventTarget =
    id && (arg === 'ficha' || arg === 'log')
      ? { id, label: params.get('titulo') || 'Evento', log: arg === 'log' }
      : undefined;
  return { page: 'events', eventsSub: parseEventsSub(arg), eventTarget };
}

const HEAD_PARSERS: Record<string, HeadParser> = {
  eventos: (arg, _decoded, query) => parseEventRoute(arg, query),
  ppp: (arg) => ({
    page: 'pppoe',
    pppScreen: PPP_SLUG_TO_SCREEN[arg] || 'sessions',
  }),
  ia: (_arg, decoded) => ({ page: 'ai', aiScope: decoded || undefined }),
  saude: () => ({ page: 'settings', settingsTab: 'saude' }),
  config: (arg) => ({ page: 'settings', settingsTab: parseSettingsTab(arg) }),
};

export function parseWorkspaceRoute(raw: string): ParsedWorkspaceRoute {
  const clean = raw.replace(/^#/, '').replace(/^\/+/, '');
  const [path, query = ''] = clean.split('?');
  const [head, arg = ''] = path.split('/');
  const decoded = arg ? decodeURIComponent(arg) : '';
  if (head === 'ficha' && decoded) return parseSheetRoute(decoded, query);
  if (head === 'sessao' && decoded) return parseSessionRoute(decoded, query);
  const special = HEAD_PARSERS[head];
  if (special) return special(arg, decoded, query);
  return { page: STATIC_ROUTE_MAP[head] || 'equipment' };
}

function formatSessionWorkspaceRoute(p: {
  sessionLogin: string;
  sessionDevice?: string;
  sessionObservation?: string;
  sessionTab?: SessionDetailTab;
}): string {
  const params = new URLSearchParams();
  if (p.sessionDevice) params.set('device', p.sessionDevice);
  if (p.sessionObservation) params.set('obs', p.sessionObservation);
  if (p.sessionTab && p.sessionTab !== 'information') {
    params.set('aba', SESSION_TAB_LABELS[p.sessionTab]);
  }
  const qs = params.toString();
  return `sessao/${encodeURIComponent(p.sessionLogin)}${qs ? '?' + qs : ''}`;
}

function formatDeviceWorkspaceRoute(
  deviceId: string,
  sheetTab?: string,
  sheetSubTab?: string,
): string {
  const params = new URLSearchParams();
  if (sheetTab && (sheetTab !== 'Resumo' || sheetSubTab))
    params.set('aba', sheetTab);
  if (sheetSubTab) params.set('sub', sheetSubTab);
  const qs = params.toString();
  return `ficha/${encodeURIComponent(deviceId)}${qs ? '?' + qs : ''}`;
}

function formatSheetDestination(p: {
  deviceId?: string;
  sheetTab?: string;
  sheetSubTab?: string;
  eventTarget?: EventDestination;
}) {
  if (
    p.eventTarget?.deviceId === p.deviceId &&
    p.eventTarget?.log &&
    p.sheetTab === 'Log' &&
    p.sheetSubTab !== 'Histórico'
  ) {
    return eventRoute(p.eventTarget);
  }
  return formatDeviceWorkspaceRoute(
    p.deviceId || '',
    p.sheetTab,
    p.sheetSubTab,
  );
}

const ROUTE_TO_SLUG: Partial<Record<RouteName, string>> = {
  companies: 'empresas',
  overview: 'visao',
  equipment: 'equipamentos',
  grupos: 'grupos',
  credentials: 'credenciais',
  lixeira: 'lixeira',
  adicionar: 'adicionar',
  saude: 'config/saude',
  ai: 'ia',
};

export function formatWorkspaceRoute(p: {
  route: RouteName;
  deviceId?: string;
  sheetTab?: string;
  sheetSubTab?: string;
  aiScope?: string;
  eventsSub?: EventsSubPage;
  eventTarget?: EventDestination;
  settingsTab?: SettingsTab;
  pppScreen?: PPPMenuScreen;
  sessionLogin?: string;
  sessionDevice?: string;
  sessionObservation?: string;
  sessionTab?: SessionDetailTab;
}): string {
  if (p.sessionLogin) {
    return formatSessionWorkspaceRoute({
      sessionLogin: p.sessionLogin,
      sessionDevice: p.sessionDevice,
      sessionObservation: p.sessionObservation,
      sessionTab: p.sessionTab,
    });
  }
  if (p.route === 'equipment' && p.deviceId) {
    return formatSheetDestination(p);
  }
  if (p.route === 'events') {
    if (p.eventTarget) return eventRoute(p.eventTarget);
    const ev: Record<EventsSubPage, string> = {
      general: 'eventos',
      drops: 'eventos/quedas',
      logs: 'eventos/logs',
    };
    return ev[p.eventsSub || 'general'];
  }
  if (p.route === 'pppoe') {
    return `ppp/${PPP_SCREEN_TO_SLUG[p.pppScreen || 'sessions'] || 'sessoes'}`;
  }
  if (p.route === 'settings') return `config/${p.settingsTab || 'conta'}`;
  if (p.route === 'ai' && p.aiScope)
    return `ia/${encodeURIComponent(p.aiScope)}`;
  return ROUTE_TO_SLUG[p.route] || 'equipamentos';
}

const STATIC_ROUTE_LABELS: Record<string, string> = {
  empresas: 'Empresas',
  visao: 'Visão geral',
  equipamentos: 'Equipamentos',
  grupos: 'Grupos',
  credenciais: 'Credenciais',
  lixeira: 'Lixeira',
  adicionar: 'Adicionar equipamento',
  saude: 'Saúde da coleta',
  config: 'Configurações',
  ia: 'Perguntar à IA',
};

function eventsRouteLabel(arg: string, query: string): string {
  const label = parseEventRoute(arg, query).eventTarget?.label;
  if (label) return label;
  if (arg === 'quedas') return 'Eventos · Quedas PPP';
  if (arg === 'logs') return 'Eventos · Logs';
  return 'Eventos';
}

function dynamicRouteLabel(
  head: string,
  arg: string,
  decoded: string,
  query: string,
  deviceLabels: Record<string, string>,
): string | null {
  const params = new URLSearchParams(query);
  const aba = params.get('aba') || '';
  const sub = params.get('sub') || '';
  if (head === 'ficha') {
    const suffix = sub || aba;
    const base = deviceLabels[decoded] || decoded || 'Ficha';
    return suffix && !params.has('evento') ? `${base} · ${suffix}` : base;
  }
  if (head === 'sessao') {
    const base = decoded || 'Sessão PPPoE';
    return aba ? `${base} · ${sessionTabLabel(aba)}` : base;
  }
  if (head === 'ppp')
    return PPP_SCREEN_LABELS[PPP_SLUG_TO_SCREEN[arg] || 'sessions'];
  if (head === 'eventos') return eventsRouteLabel(arg, query);
  return null;
}

export function workspaceRouteLabel(
  route: string,
  deviceLabels: Record<string, string>,
): string {
  const clean = route.replace(/^#/, '');
  const [path, query = ''] = clean.split('?');
  const [head, arg = ''] = path.split('/');
  const decoded = arg ? decodeURIComponent(arg) : '';
  const dynamic = dynamicRouteLabel(head, arg, decoded, query, deviceLabels);
  if (dynamic) return dynamic;
  return STATIC_ROUTE_LABELS[head] || head || 'Equipamentos';
}

export function retainedWorkspaceRoute(route: string) {
  const parsed = parseWorkspaceRoute(route);
  if (parsed.page === 'sessao') {
    return parsed.session?.device ? route : undefined;
  }
  const { page } = parsed;
  if (
    page === 'equipment' ||
    page === 'pppoe' ||
    page === 'events' ||
    page === 'saude'
  ) {
    return route;
  }
}
