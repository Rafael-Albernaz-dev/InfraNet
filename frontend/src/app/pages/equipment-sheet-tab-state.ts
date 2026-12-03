import { useCallback, useContext, useEffect, useState } from 'react';
import type { SessionRoute } from '../../features/equipment/session-navigation';
import type { PPPoETab } from '../../features/pppoe/pppoe-state';
import { NavigationControlsContext } from '../navigation-controls';
import type { Props } from './equipment-detail';

const PPP_VALID_SUBS: readonly PPPoETab[] = [
  'sessions',
  'servers',
  'radius',
  'secrets',
  'profiles',
  'l2tp',
  'history',
];

function pickSheetTab(
  override: boolean,
  retainedTab: string | undefined,
  navTab: string | undefined,
  localTab: string,
): string {
  if (override) return retainedTab || 'Resumo';
  return navTab ?? localTab;
}

function pickSheetSubTab(
  override: boolean,
  retainedSubTab: string | undefined,
  navSubTab: string | undefined,
  localSubTab: string,
): string {
  if (override) return retainedSubTab || '';
  return navSubTab ?? localSubTab;
}

export function useSheetTabState(
  p: Props,
  sessionRoute: React.ContextType<typeof SessionRoute>,
  allowed: string[],
) {
  const nav = useContext(NavigationControlsContext);
  const linked =
    p.sessionTarget?.deviceID === p.selected.id ||
    sessionRoute?.target?.device === p.selected.id;
  const [localTab, setLocalTab] = useState(() => {
    if (linked) return 'PPP';
    if (sessionRoute?.returnOrigin === p.selected.id) return 'Cliente';
    return 'Resumo';
  });
  const [localSubTab, setLocalSubTab] = useState('');
  const useRetainedOverride = p.retainedActive === false;
  const rawTab = pickSheetTab(
    useRetainedOverride,
    p.retainedTab,
    nav?.sheetTab,
    localTab,
  );
  const normalTab = allowed.includes(rawTab) ? rawTab : 'Resumo';
  const tab = linked ? 'PPP' : normalTab;
  const subTab = pickSheetSubTab(
    useRetainedOverride,
    p.retainedSubTab,
    nav?.sheetSubTab,
    localSubTab,
  );
  const setTab = useCallback(
    (next: string, nextSub = '') => {
      if (sessionRoute?.active && sessionRoute.target?.inSheet) {
        sessionRoute.leave();
      }
      if (nav) nav.setSheetTab(next, nextSub);
      else {
        setLocalTab(next);
        setLocalSubTab(nextSub);
      }
    },
    [nav, sessionRoute],
  );
  const setSubTab = useCallback(
    (next: string) => {
      if (nav) nav.setSheetSubTab(next);
      else setLocalSubTab(next);
    },
    [nav],
  );
  useEffect(() => {
    if (sessionRoute?.returnOrigin === p.selected.id)
      sessionRoute.consumeReturnOrigin?.();
  }, [sessionRoute, p.selected.id]);
  const pppTab: PPPoETab = PPP_VALID_SUBS.includes(subTab as PPPoETab)
    ? (subTab as PPPoETab)
    : 'sessions';
  return { tab, subTab, setTab, setSubTab, pppTab };
}
