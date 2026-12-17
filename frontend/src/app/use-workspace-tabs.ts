import { useCallback, useEffect, useRef, useState } from 'react';
import type { WorkspaceTabItem } from '../shared/workspace-context';
import { parseWorkspaceRoute, workspaceRouteLabel } from './workspace-route';

type StoredTabs = { tabs: WorkspaceTabItem[]; activeIndex: number };
type TabsState = {
  profile: string;
  tabs: WorkspaceTabItem[];
  activeIndex: number;
  closed: WorkspaceTabItem[];
};

const STORAGE_PREFIX = 'infranet:ws-tabs:v1:';
const MAX_TABS = 20;
const MAX_CLOSED = 20;

let tabSeq = 1;
function nextTabId(): string {
  tabSeq += 1;
  return `tab-${tabSeq}`;
}

function readStoredTabs(profileId: string): StoredTabs | null {
  if (!profileId || typeof localStorage === 'undefined') return null;
  try {
    const raw = localStorage.getItem(STORAGE_PREFIX + profileId);
    if (!raw) return null;
    const parsed = JSON.parse(raw) as StoredTabs;
    if (!Array.isArray(parsed.tabs) || parsed.tabs.length === 0) return null;
    const valid = parsed.tabs
      .filter(
        (t): t is WorkspaceTabItem =>
          typeof t?.route === 'string' && t.route.trim() !== '',
      )
      .slice(0, MAX_TABS)
      .map((t) => ({
        id: typeof t.id === 'string' && t.id ? t.id : nextTabId(),
        route: t.route,
        label: typeof t.label === 'string' && t.label ? t.label : t.route,
      }));
    if (valid.length === 0) return null;
    return {
      tabs: valid,
      activeIndex: Math.max(
        0,
        Math.min(parsed.activeIndex || 0, valid.length - 1),
      ),
    };
  } catch {
    return null;
  }
}

function writeStoredTabs(profileId: string, state: StoredTabs) {
  if (!profileId || typeof localStorage === 'undefined') return;
  try {
    const payload: StoredTabs = {
      tabs: state.tabs.map(({ id, route, label }) => ({ id, route, label })),
      activeIndex: state.activeIndex,
    };
    localStorage.setItem(STORAGE_PREFIX + profileId, JSON.stringify(payload));
  } catch {
    // Ignore storage quota errors.
  }
}

function loadCompanyTabs(
  profileId: string,
  route: string,
  label: string,
): TabsState {
  const saved = readStoredTabs(profileId);
  if (saved) {
    return {
      profile: profileId,
      tabs: saved.tabs,
      activeIndex: saved.activeIndex,
      closed: [],
    };
  }
  return {
    profile: profileId,
    tabs: [{ id: nextTabId(), route, label }],
    activeIndex: 0,
    closed: [],
  };
}

function resolveTabLabel(
  active: WorkspaceTabItem | undefined,
  currentRoute: string,
  currentLabel: string,
): string {
  if (
    active &&
    active.route === currentRoute &&
    currentRoute.startsWith('ficha/') &&
    currentLabel === workspaceRouteLabel(currentRoute, {})
  ) {
    return active.label;
  }
  return currentLabel;
}

function useWorkspaceTabEffects(p: {
  state: TabsState;
  stateRef: React.RefObject<TabsState>;
  isSecondary: boolean;
  authenticated: boolean;
  toast: string;
  setToast: (msg: string) => void;
  closeTab: (index: number) => void;
  reopenClosedTab: () => void;
  doc?: Document;
}) {
  const {
    state,
    stateRef,
    isSecondary,
    authenticated,
    toast,
    setToast,
    closeTab,
    reopenClosedTab,
    doc,
  } = p;
  useEffect(() => {
    stateRef.current = state;
    if (!isSecondary && authenticated && state.profile) {
      writeStoredTabs(state.profile, {
        tabs: state.tabs,
        activeIndex: state.activeIndex,
      });
    }
  }, [stateRef, isSecondary, authenticated, state]);

  useEffect(() => {
    if (!toast || !doc) return;
    const dismiss = () => setToast('');
    doc.addEventListener('click', dismiss);
    return () => doc.removeEventListener('click', dismiss);
  }, [toast, doc, setToast]);

  useEffect(() => {
    const target = doc?.defaultView;
    if (isSecondary || !authenticated || !target) return;
    const onKeyDown = (e: KeyboardEvent) => {
      if (!e.ctrlKey || e.altKey || e.metaKey || e.defaultPrevented) return;
      const close = !e.shiftKey && e.key.toLowerCase() === 'w';
      const reopen = e.shiftKey && e.key.toLowerCase() === 't';
      if (!close && !reopen) return;
      e.preventDefault();
      if (
        e.repeat ||
        doc.querySelector('[role="dialog"]:not([aria-hidden="true"])')
      )
        return;
      if (close) closeTab(stateRef.current.activeIndex);
      else reopenClosedTab();
    };
    target.addEventListener('keydown', onKeyDown);
    return () => target.removeEventListener('keydown', onKeyDown);
  }, [isSecondary, authenticated, closeTab, stateRef, reopenClosedTab, doc]);
}

function syncTabsOnRouteChange(
  state: TabsState,
  currentRoute: string,
  currentLabel: string,
): TabsState | null {
  const active = state.tabs[state.activeIndex];
  const nextLabel = resolveTabLabel(active, currentRoute, currentLabel);
  if (active && active.route === currentRoute && active.label === nextLabel) {
    return null;
  }
  return {
    ...state,
    tabs: state.tabs.map((t, i) =>
      i === state.activeIndex
        ? { ...t, route: currentRoute, label: nextLabel }
        : t,
    ),
  };
}

export function useWorkspaceTabs(p: {
  profileId: string;
  currentRoute: string;
  currentLabel: string;
  isSecondary: boolean;
  authenticated: boolean;
  navigateRoute: (route: string) => void;
  doc?: Document;
}) {
  const {
    profileId,
    currentRoute,
    currentLabel,
    isSecondary,
    authenticated,
    navigateRoute,
    doc,
  } = p;
  const [state, setState] = useState<TabsState>(() =>
    !isSecondary && authenticated && profileId
      ? loadCompanyTabs(profileId, currentRoute, currentLabel)
      : {
          profile: '',
          tabs: [
            { id: nextTabId(), route: 'equipamentos', label: 'Equipamentos' },
          ],
          activeIndex: 0,
          closed: [],
        },
  );
  const [prevNav, setPrevNav] = useState({
    route: currentRoute,
    label: currentLabel,
  });

  if (
    !isSecondary &&
    authenticated &&
    profileId &&
    state.profile !== profileId
  ) {
    setState(loadCompanyTabs(profileId, currentRoute, currentLabel));
  } else if (
    !isSecondary &&
    authenticated &&
    profileId &&
    (prevNav.route !== currentRoute || prevNav.label !== currentLabel)
  ) {
    setPrevNav({ route: currentRoute, label: currentLabel });
    const synced = syncTabsOnRouteChange(state, currentRoute, currentLabel);
    if (synced) setState(synced);
  }

  const stateRef = useRef(state);
  const [toast, setToast] = useState('');
  const actions = useWorkspaceTabActions(
    stateRef,
    setState,
    navigateRoute,
    setToast,
  );
  useWorkspaceTabEffects({
    state,
    stateRef,
    isSecondary,
    authenticated,
    toast,
    setToast,
    closeTab: actions.closeTab,
    reopenClosedTab: actions.reopenClosedTab,
    doc,
  });

  return {
    activate(id: string) {
      setState((prev) => {
        const activeIndex = prev.tabs.findIndex((tab) => tab.id === id);
        return activeIndex < 0 || activeIndex === prev.activeIndex
          ? prev
          : { ...prev, activeIndex };
      });
    },
    tabs: state.tabs,
    activeIndex: state.activeIndex,
    closedCount: state.closed.length,
    toast,
    dismissToast: () => setToast(''),
    ...actions,
  };
}

function matchingSession(tabs: WorkspaceTabItem[], route: string) {
  const session = parseWorkspaceRoute(route).session;
  if (!session) return -1;
  return tabs.findIndex((t) => {
    const other = parseWorkspaceRoute(t.route).session;
    return (
      other?.login === session.login &&
      other.device === session.device &&
      (other.tab ?? 'information') === (session.tab ?? 'information')
    );
  });
}

function useTabNavigationActions(
  stateRef: React.RefObject<TabsState>,
  setState: React.Dispatch<React.SetStateAction<TabsState>>,
  navigateRoute: (route: string) => void,
  setToast: (msg: string) => void,
) {
  const openTab = useCallback(
    (route: string, label?: string, foreground = false) => {
      const nextLabel = label || workspaceRouteLabel(route, {});
      setState((prev) => {
        const existing = matchingSession(prev.tabs, route);
        if (existing >= 0)
          return foreground
            ? {
                ...prev,
                activeIndex: existing,
                tabs: prev.tabs.map((t, i) =>
                  i === existing ? { ...t, route, unread: false } : t,
                ),
              }
            : prev;
        const nextTabs = [
          ...prev.tabs.slice(0, MAX_TABS - 1),
          {
            id: nextTabId(),
            route,
            label: nextLabel,
            unread: !foreground,
            originId: parseWorkspaceRoute(route).session
              ? prev.tabs[prev.activeIndex]?.id
              : undefined,
          },
        ];
        return {
          ...prev,
          tabs: nextTabs,
          activeIndex: foreground ? nextTabs.length - 1 : prev.activeIndex,
        };
      });
      if (foreground) {
        setToast('');
        navigateRoute(route);
      } else {
        setToast(`Aberta em nova aba: ${nextLabel}. Você continua aqui.`);
      }
    },
    [setState, navigateRoute, setToast],
  );

  const selectTab = useCallback(
    (index: number) => {
      const target = stateRef.current.tabs[index];
      if (!target) return;
      setToast('');
      setState((prev) => ({
        ...prev,
        activeIndex: index,
        tabs: prev.tabs.map((t, i) =>
          i === index && t.unread ? { ...t, unread: false } : t,
        ),
      }));
      navigateRoute(target.route);
    },
    [stateRef, setState, navigateRoute, setToast],
  );

  return { openTab, selectTab };
}

function useWorkspaceTabActions(
  stateRef: React.RefObject<TabsState>,
  setState: React.Dispatch<React.SetStateAction<TabsState>>,
  navigateRoute: (route: string) => void,
  setToast: (msg: string) => void,
) {
  const { openTab, selectTab } = useTabNavigationActions(
    stateRef,
    setState,
    navigateRoute,
    setToast,
  );

  const closeTab = useCallback(
    (index: number) => {
      const cur = stateRef.current;
      if (cur.tabs.length < 2 || !cur.tabs[index]) return;
      const removed = cur.tabs[index];
      const nextTabs = cur.tabs.filter((_, i) => i !== index);
      let nextActive = cur.activeIndex;
      if (nextActive >= index && nextActive > 0) nextActive -= 1;
      if (nextActive >= nextTabs.length) nextActive = nextTabs.length - 1;
      setState({
        ...cur,
        tabs: nextTabs.map((t, i) =>
          i === nextActive && t.unread ? { ...t, unread: false } : t,
        ),
        activeIndex: nextActive,
        closed: [
          ...cur.closed.slice(-(MAX_CLOSED - 1)),
          { ...removed, unread: false },
        ],
      });
      if (index === cur.activeIndex && nextTabs[nextActive]) {
        navigateRoute(nextTabs[nextActive].route);
      }
    },
    [stateRef, setState, navigateRoute],
  );

  const closeOtherTabs = useCallback(
    (index: number) => {
      const cur = stateRef.current;
      const kept = cur.tabs[index];
      if (!kept || cur.tabs.length < 2) return;
      const others = cur.tabs.filter((_, i) => i !== index);
      setState({
        ...cur,
        tabs: [{ ...kept, unread: false }],
        activeIndex: 0,
        closed: [...cur.closed, ...others].slice(-MAX_CLOSED),
      });
      navigateRoute(kept.route);
    },
    [stateRef, setState, navigateRoute],
  );

  const reopenClosedTab = useCallback(() => {
    const cur = stateRef.current;
    if (cur.closed.length === 0) return;
    const restored = {
      ...cur.closed[cur.closed.length - 1],
      id: nextTabId(),
      unread: false,
    };
    const nextTabs = [...cur.tabs.slice(0, MAX_TABS - 1), restored];
    setToast('');
    setState({
      ...cur,
      tabs: nextTabs,
      activeIndex: nextTabs.length - 1,
      closed: cur.closed.slice(0, -1),
    });
    navigateRoute(restored.route);
  }, [stateRef, setState, navigateRoute, setToast]);

  return { openTab, selectTab, closeTab, closeOtherTabs, reopenClosedTab };
}
