import { useCallback, useEffect, useRef, useState } from 'react';
import { createPerformAction } from './app-perform';
import { UnauthenticatedShell } from './app-session';
import {
  useAccessSession,
  useBrandState,
} from '../features/access/access-session';
import { AuthenticatedShell } from './authenticated-shell';
import type { Page, RouteName } from './desktop';
import { normalizeRoute } from '../features/access/desktop-model';
import { useInventoryNavigation } from '../features/inventory/inventory-navigation';
import type { NavigationAttempt } from '../shared/navigation-guard';
import type { SessionRouteTarget } from '../features/equipment/session-navigation';
import { SessionRoute } from '../features/equipment/session-navigation';
import '../shared/ui/kit.css';
import '../shared/ui/tokens.css';
import { useNavigationHistory } from './use-navigation-history';
import {
  NavigationControlsContext,
  type EventsSubPage,
  type SessionDetailTab,
} from './navigation-controls';
import { detectSecondaryWindow, type PPPMenuScreen } from './workspace-route';
import { CollectorInstall } from '../features/access/collector/collector-install';
import { CollectorInvitation } from '../features/access/collector/collector-invitation';
import {
  CollectorJourneyContext,
  type CollectorJourney,
} from '../features/access/collector/collector-journey-context';
import type { Result } from '../platform/wails/access';

type ScreenSubState = {
  sheetTab: string;
  sheetSubTab: string;
  eventsSub: EventsSubPage;
  pppScreen: PPPMenuScreen;
  sessionTab: SessionDetailTab;
};

function eventsHash(sub: EventsSubPage): string {
  if (sub === 'drops') return '#eventos/quedas';
  if (sub === 'logs') return '#eventos/logs';
  return '#eventos';
}

function useRouteHash(p: {
  root: HTMLDivElement | null;
  authenticated: boolean;
  profileId: string;
  route: RouteName;
  eventsSub: EventsSubPage;
  sessionActive: boolean;
  sessionLogin?: string;
  onEventsHash: (sub: EventsSubPage) => void;
}) {
  const {
    root,
    authenticated,
    profileId,
    route,
    eventsSub,
    sessionActive,
    sessionLogin,
    onEventsHash,
  } = p;
  useEffect(() => {
    const win = root?.ownerDocument.defaultView;
    if (!win) return;
    if (sessionActive && sessionLogin) {
      win.history.replaceState(
        null,
        '',
        '#sessao/' + encodeURIComponent(sessionLogin),
      );
    } else if (route === 'events') {
      win.history.replaceState(null, '', eventsHash(eventsSub));
    } else if (
      win.location.hash.startsWith('#sessao/') ||
      win.location.hash.startsWith('#eventos') ||
      win.location.hash === '#ppp/historico'
    ) {
      win.history.replaceState(null, '', '#equipamentos');
    }
  }, [root, route, eventsSub, sessionActive, sessionLogin]);
  useEffect(() => {
    const win = root?.ownerDocument.defaultView;
    if (!win || !authenticated || !profileId) return;
    const onHash = () => {
      if (
        win.location.hash === '#eventos/quedas' ||
        win.location.hash === '#ppp/historico'
      ) {
        onEventsHash('drops');
      } else if (win.location.hash === '#eventos/logs') {
        onEventsHash('logs');
      } else if (win.location.hash === '#eventos') {
        onEventsHash('general');
      }
    };
    win.addEventListener('hashchange', onHash);
    return () => win.removeEventListener('hashchange', onHash);
  }, [root, authenticated, profileId, onEventsHash]);
}

function resolveHistorySubTab(
  route: RouteName,
  activeDevice: string,
  sub: ScreenSubState,
): string | undefined {
  if (route === 'events') return sub.eventsSub;
  if (activeDevice) return sub.sheetSubTab;
  return undefined;
}

function nextSubAfterRestore(
  prev: ScreenSubState,
  step: { route: RouteName; device: string; tab?: string; subTab?: string },
): ScreenSubState {
  return {
    ...prev,
    sheetTab: step.device ? step.tab || 'Resumo' : prev.sheetTab,
    sheetSubTab: step.device ? step.subTab || '' : prev.sheetSubTab,
    eventsSub:
      step.route === 'events'
        ? (step.subTab as EventsSubPage) || 'general'
        : prev.eventsSub,
  };
}

function isSessionRouteActive(
  route: RouteName,
  selected: SessionRouteTarget | undefined,
  detailOpen: boolean,
): boolean {
  if (!selected) return false;
  if (route === 'sessao') return true;
  return Boolean(selected.inSheet) && route === 'equipment' && detailOpen;
}

function useSubScreenState() {
  const [sub, setSub] = useState<ScreenSubState>({
    sheetTab: 'Resumo',
    sheetSubTab: '',
    eventsSub: 'general',
    pppScreen: 'sessions',
    sessionTab: 'information',
  });
  const setEventsSub = useCallback((eventsSub: EventsSubPage) => {
    setSub((prev) => ({ ...prev, eventsSub }));
  }, []);
  const setPPPScreen = useCallback((pppScreen: PPPMenuScreen) => {
    setSub((prev) => ({ ...prev, pppScreen }));
  }, []);
  const setSessionTab = useCallback((sessionTab: SessionDetailTab) => {
    setSub((prev) => ({ ...prev, sessionTab }));
  }, []);
  return { sub, setSub, setEventsSub, setPPPScreen, setSessionTab };
}

function useAppNavigation(p: {
  root: HTMLDivElement | null;
  route: RouteName;
  setPage: (page: Page) => void;
  session: ReturnType<typeof useAccessSession>;
  inv: ReturnType<typeof useInventoryNavigation>;
  attemptNavigation: NavigationAttempt;
}) {
  const { root, route, setPage, session, inv, attemptNavigation } = p;
  const [sessionTarget, setSessionTarget] = useState<{
    scope: string;
    target: SessionRouteTarget;
  }>();
  const [returnOrigin, setReturnOrigin] = useState('');
  const { sub, setSub, setEventsSub, setPPPScreen, setSessionTab } =
    useSubScreenState();
  const selectedSession =
    sessionTarget?.scope === inv.navigationPair
      ? sessionTarget.target
      : undefined;
  const sessionActive = isSessionRouteActive(
    route,
    selectedSession,
    inv.inventoryDetail,
  );
  const activeDevice =
    (route === 'equipment' || sessionActive) && inv.inventoryDetail
      ? inv.inventoryTarget.id
      : '';
  const history = useNavigationHistory({
    root,
    scope: inv.navigationPair,
    authenticated: session.view.authenticated,
    step: {
      route,
      device: activeDevice,
      tab: activeDevice ? sub.sheetTab : undefined,
      subTab: resolveHistorySubTab(route, activeDevice, sub),
      session: sessionActive ? selectedSession : undefined,
    },
    attempt: attemptNavigation,
    blocked:
      session.busy || session.securityLockedRef.current || inv.inventoryBlocked,
    restore: (step) => {
      setReturnOrigin(
        sessionActive && selectedSession?.originDevice === step.device
          ? step.device
          : '',
      );
      if (inv.inventoryDetail && step.device !== inv.inventoryTarget.id)
        inv.detailBack.current?.();
      inv.selectInventory(step.device);
      setSessionTarget(
        step.session
          ? { scope: inv.navigationPair, target: step.session }
          : undefined,
      );
      setSub((prev) => nextSubAfterRestore(prev, step));
      setPage(step.route);
    },
  });
  const setSheetTab = useCallback(
    (tab: string, nextSub = '') => {
      setSessionTarget((prev) => (prev?.target.inSheet ? undefined : prev));
      setSub((prev) => ({ ...prev, sheetTab: tab, sheetSubTab: nextSub }));
    },
    [setSub],
  );
  const setSheetSubTab = useCallback(
    (sheetSubTab: string) => {
      setSessionTarget((prev) => (prev?.target.inSheet ? undefined : prev));
      setSub((prev) => ({ ...prev, sheetSubTab }));
    },
    [setSub],
  );
  const openSession = useCallback(
    (target: SessionRouteTarget) => {
      setReturnOrigin('');
      const insideConcentrator =
        !target.originPPP &&
        route === 'equipment' &&
        inv.inventoryDetail &&
        inv.inventoryTarget.id === target.device;
      setSub((prev) => ({
        ...prev,
        sheetTab: insideConcentrator ? 'PPP' : prev.sheetTab,
        sessionTab: target.tab || 'information',
      }));
      if (insideConcentrator) {
        setSessionTarget({
          scope: inv.navigationPair,
          target: { ...target, inSheet: true },
        });
        return;
      }
      setSessionTarget({ scope: inv.navigationPair, target });
      setPage('sessao');
    },
    [
      route,
      inv.inventoryDetail,
      inv.inventoryTarget.id,
      inv.navigationPair,
      setPage,
      setSub,
    ],
  );
  const leaveSession = useCallback(() => {
    setSessionTarget(undefined);
    if (route === 'sessao') setPage('equipment');
  }, [route, setPage]);
  return {
    sub,
    setSheetTab,
    setSheetSubTab,
    setEventsSub,
    setPPPScreen,
    setSessionTab,
    selectedSession,
    sessionActive,
    returnOrigin,
    consumeReturnOrigin: () => setReturnOrigin(''),
    openSession,
    leaveSession,
    history,
  };
}

export default function App() {
  const [journey, setJourney] = useState<CollectorJourney>();
  const [collectorWorkflows, setCollectorWorkflows] = useState(false);
  return (
    <CollectorJourneyContext.Provider
      value={collectorWorkflows ? { open: setJourney } : null}
    >
      <AppSurface
        journey={journey}
        closeJourney={() => setJourney(undefined)}
        setCollectorWorkflows={setCollectorWorkflows}
      />
    </CollectorJourneyContext.Provider>
  );
}

type AppSurfaceProps = {
  journey?: CollectorJourney;
  closeJourney: () => void;
  setCollectorWorkflows: (supported: boolean) => void;
};

function AppSurface({
  journey,
  closeJourney,
  setCollectorWorkflows,
}: AppSurfaceProps) {
  const [theme, setTheme] = useState('light');
  const [page, setPage] = useState<Page>('companies');
  const [root, setRoot] = useState<HTMLDivElement | null>(null);
  // The first navigation replaces the address that marks an extra window.
  const [secondary] = useState(detectSecondaryWindow);
  const { attemptNavigation, registerNavigationGuard } =
    useNavigationAttempt(root);
  const route = normalizeRoute(page);
  const session = useCollectorAccessSession(
    setPage,
    setTheme,
    setCollectorWorkflows,
    root?.ownerDocument,
  );
  const inv = useInventoryNavigation(
    session.view.profile_id,
    session.view.activation_id,
    session.navigationActivation,
  );
  const nav = useAppNavigation({
    root,
    route,
    setPage,
    session,
    inv,
    attemptNavigation,
  });
  const openEventsFromHash = useCallback(
    (nextSub: EventsSubPage) => {
      if (session.securityLockedRef.current) return;
      attemptNavigation(() => {
        nav.setEventsSub(nextSub);
        setPage('events');
      });
    },
    [attemptNavigation, session.securityLockedRef, nav],
  );
  useRouteHash({
    root,
    authenticated: session.view.authenticated,
    profileId: session.view.profile_id,
    route,
    eventsSub: nav.sub.eventsSub,
    sessionActive: nav.sessionActive,
    sessionLogin: nav.selectedSession?.login,
    onEventsHash: openEventsFromHash,
  });
  const brand = useBrandState(session.view, session.connected);
  const perform = createPerformAction(session);
  if (journey)
    return (
      <CollectorJourneyScreen
        {...{ journey, closeJourney, session, theme, setPage, setRoot }}
      />
    );
  if (!session.view.authenticated || session.view.must_change_password)
    return (
      <UnauthenticatedShell
        setRoot={setRoot}
        theme={theme}
        setTheme={setTheme}
        session={session}
        perform={perform}
      />
    );
  return (
    <NavigationControlsContext.Provider
      value={{
        back: nav.history.back,
        forward: nav.history.forward,
        canBack: nav.history.canBack,
        canForward: nav.history.canForward,
        sheetTab: nav.sub.sheetTab,
        sheetSubTab: nav.sub.sheetSubTab,
        setSheetTab: nav.setSheetTab,
        setSheetSubTab: nav.setSheetSubTab,
        eventsSub: nav.sub.eventsSub,
        setEventsSub: nav.setEventsSub,
        pppScreen: nav.sub.pppScreen,
        setPPPScreen: nav.setPPPScreen,
        sessionTab: nav.sub.sessionTab,
        setSessionTab: nav.setSessionTab,
      }}
    >
      <SessionRoute.Provider
        value={{
          active: nav.sessionActive,
          target: nav.sessionActive ? nav.selectedSession : undefined,
          returnOrigin: nav.returnOrigin,
          consumeReturnOrigin: nav.consumeReturnOrigin,
          open: nav.openSession,
          back: nav.history.back,
          leave: nav.leaveSession,
        }}
      >
        <AuthenticatedShell
          secondary={secondary}
          registerNavigationGuard={registerNavigationGuard}
          attemptNavigation={attemptNavigation}
          root={root}
          setRoot={setRoot}
          theme={theme}
          route={route}
          eventsSub={nav.sub.eventsSub}
          setEventsSub={nav.setEventsSub}
          selectedSession={nav.sessionActive ? nav.selectedSession : undefined}
          openSession={nav.openSession}
          leaveSession={nav.leaveSession}
          setPage={setPage}
          session={session}
          inv={inv}
          brand={brand}
          perform={perform}
        />
      </SessionRoute.Provider>
    </NavigationControlsContext.Provider>
  );
}

function useNavigationAttempt(root: HTMLDivElement | null) {
  const navigationGuardRef = useRef<NavigationAttempt | undefined>(undefined);
  const registerNavigationGuard = useCallback((attempt?: NavigationAttempt) => {
    navigationGuardRef.current = attempt;
  }, []);
  const attemptNavigation = useCallback(
    (action: () => void) => {
      if (navigationGuardRef.current) navigationGuardRef.current(action);
      else if (!root?.querySelector('[role="dialog"]')) action();
    },
    [root],
  );
  return { registerNavigationGuard, attemptNavigation };
}

function useCollectorAccessSession(
  setPage: (page: Page) => void,
  setTheme: (theme: string) => void,
  setCollectorWorkflows: (supported: boolean) => void,
  doc: Document | undefined,
) {
  const session = useAccessSession(setPage, setTheme, doc);
  const enabled = session.view.collector_workflows === true;
  useEffect(
    () => setCollectorWorkflows(enabled),
    [enabled, setCollectorWorkflows],
  );
  return session;
}

function CollectorJourneyScreen({
  journey,
  closeJourney,
  session,
  theme,
  setPage,
  setRoot,
}: {
  journey: CollectorJourney;
  closeJourney: () => void;
  session: ReturnType<typeof useAccessSession>;
  theme: string;
  setPage: (page: Page) => void;
  setRoot: (root: HTMLDivElement | null) => void;
}) {
  const accept = (result?: Result) => {
    if (result) {
      session.accept(result);
      setPage(result.profile_id ? 'overview' : 'companies');
    }
    closeJourney();
  };
  return (
    <div ref={setRoot} className="app" data-theme={theme} data-route={journey}>
      {journey === 'invite' ? (
        <CollectorInvitation
          close={closeJourney}
          accept={accept}
          backLabel={
            session.view.authenticated
              ? 'Voltar às empresas'
              : 'Voltar ao login'
          }
        />
      ) : (
        <CollectorInstall
          mode={journey}
          host={session.view.collector_host || ''}
          close={closeJourney}
          accept={accept}
        />
      )}
    </div>
  );
}
