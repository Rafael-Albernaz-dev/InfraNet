import { createContext } from 'react';

export const overviewShortcuts = {
  online: ['equipamentos', 'Equipamentos online'],
  outage: ['equipamentos', 'Equipamentos fora do ar'],
  'cpe-offline': ['equipamentos', 'CPEs sem resposta'],
  ppp: ['ppp/sessoes', 'Sessões PPPoE online'],
  events: ['eventos', 'Eventos críticos ou em curso'],
} as const;

export type OverviewShortcut = keyof typeof overviewShortcuts;
export const OverviewShortcutContext = createContext<
  OverviewShortcut | undefined
>(undefined);

export function overviewShortcutRoute(key: OverviewShortcut) {
  return `${overviewShortcuts[key][0]}?visao=${key}`;
}

export function applyOverviewShortcut(
  route: string,
  shortcut?: OverviewShortcut,
) {
  return shortcut && overviewShortcuts[shortcut][0] === route
    ? overviewShortcutRoute(shortcut)
    : route;
}

export function readOverviewShortcut(
  route: string,
): OverviewShortcut | undefined {
  const [path, query] = route.replace(/^#?\/*/, '').split('?');
  const key = new URLSearchParams(query).get('visao');
  if (!key || !Object.hasOwn(overviewShortcuts, key)) return undefined;
  const shortcut = key as OverviewShortcut;
  return path === overviewShortcuts[shortcut][0] ? shortcut : undefined;
}
