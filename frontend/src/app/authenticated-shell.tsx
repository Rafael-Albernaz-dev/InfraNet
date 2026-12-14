import {
  OverviewShortcutContext,
  readOverviewShortcut,
} from '../shared/overview-shortcut';
import { OverviewPage } from './pages/overview';
import { useCallback } from 'react';
import { TablePreferenceProvider } from './table-preference-provider';
import { NetworkPulseProvider } from '../features/equipment/network-pulse';
import type { PerformFn } from '../features/access/access-session';
import {
  createBrandSaver,
  useAccessSession,
  useBrandState,
} from '../features/access/access-session';
import { AuthenticatedOverlays } from './app-session';
import type { Page } from './desktop';
import { Desktop } from './desktop';
import {
  normalizeRoute,
  type RouteName,
} from '../features/access/desktop-model';
import {
  renderEvents,
  renderInventory,
  renderRetainedWorkspace,
} from './shell-workspace-pages';
import { renderSidePages } from './shell-side-pages';
import type { EventsSubPage } from './navigation-controls';
import type { useInventoryNavigation } from '../features/inventory/inventory-navigation';
import type { NavigationAttempt } from '../shared/navigation-guard';
import { NavigationGuard } from '../shared/navigation-guard';
import { access } from '../platform/wails/presentation';
import { WorkspaceContext } from '../shared/workspace-context';
import {
  formatWorkspaceRoute,
  retainedWorkspaceRoute,
  type SecondaryWindow,
} from './workspace-route';
import { WorkspaceTabBar } from './workspace-tabs';
import type { SessionRouteTarget } from '../features/equipment/session-navigation';
import { ConsoleWorkspace } from './console-workspace';
import { NativeConsole } from './native-console';
import { CollectorProvider } from '../features/access/collector/collector-provider';
import { collectorAPI } from '../platform/wails/collector';
import { useShellWorkspace } from './use-shell-workspace';

function createDesktopNavigator(
  props: AuthenticatedShellProps,
  close: () => void,
) {
  return (next: Page) => {
    if (props.session.securityLockedRef.current) return;
    const navigate = () => {
      props.session.invalidate();
      if (normalizeRoute(next) === 'equipment') {
        props.inv.detailBack.current?.();
        props.inv.selectInventory('');
      }
      props.setPage(normalizeRoute(next));
      close();
    };
    props.attemptNavigation(navigate);
  };
}

export type AuthenticatedShellProps = {
  secondary: SecondaryWindow;
  theme: string;
  route: RouteName;
  eventsSub: EventsSubPage;
  setEventsSub: (sub: EventsSubPage) => void;
  selectedSession?: SessionRouteTarget;
  openSession: (target: SessionRouteTarget) => void;
  leaveSession: () => void;
  setPage: (p: Page) => void;
  session: ReturnType<typeof useAccessSession>;
  inv: ReturnType<typeof useInventoryNavigation>;
  brand: ReturnType<typeof useBrandState>;
  perform: PerformFn;
  registerNavigationGuard: (attempt?: NavigationAttempt) => void;
  attemptNavigation: NavigationAttempt;
  root: HTMLDivElement | null;
  setRoot: (root: HTMLDivElement | null) => void;
};

export function AuthenticatedShell(props: AuthenticatedShellProps) {
  const { view, connected } = props.session;
  const { secondary } = props;
  if (/^(terminal|ping)\//.test(secondary.initialRoute)) {
    return (
      <NativeConsole
        route={secondary.initialRoute}
        profile={view.profile_id}
        activation={view.activation_id}
        theme={props.theme}
      />
    );
  }
  return (
    <NetworkPulseProvider
      key={`${view.profile_id}|${props.session.navigationActivation}`}
      profile={view.profile_id}
      activation={view.activation_id}
      connected={connected}
      doc={props.root?.ownerDocument}
    >
      <TablePreferenceProvider
        profile={view.profile_id}
        activation={view.activation_id}
        account={view.name}
      >
        <AuthenticatedContent {...props} />
      </TablePreferenceProvider>
    </NetworkPulseProvider>
  );
}

function currentWorkspaceCacheKey(
  props: AuthenticatedShellProps,
  ws: ReturnType<typeof useShellWorkspace>,
) {
  if (props.selectedSession?.inSheet) {
    return retainedWorkspaceRoute(
      formatWorkspaceRoute({
        route: props.route,
        deviceId: ws.deviceId,
        sheetTab: 'PPP',
        eventsSub: props.eventsSub,
      }),
    );
  }
  if (props.selectedSession && !props.selectedSession.originPPP) {
    return undefined;
  }
  return retainedWorkspaceRoute(ws.currentRoute);
}

function retainedPanelKey(tabId: string, route: string) {
  const [path, query] = route.split('?');
  if (path.startsWith('ficha/')) return JSON.stringify([tabId, path]);
  if (path.startsWith('sessao/')) {
    const device = new URLSearchParams(query).get('device');
    return JSON.stringify([tabId, path, device]);
  }
  return route;
}

function buildWorkspaceCache(
  props: AuthenticatedShellProps,
  ws: ReturnType<typeof useShellWorkspace>,
  inventoryProps: Parameters<typeof renderInventory>[0],
  openEquipment: (id: string) => void,
) {
  const currentRoute = currentWorkspaceCacheKey(props, ws);
  const tabId = ws.wsTabs.tabs[ws.wsTabs.activeIndex]?.id || '';
  const current = currentRoute && retainedPanelKey(tabId, currentRoute);
  const routes = new Map<string, string>();
  const preloadKeys: string[] = [];
  const tabPrefixes = ws.wsTabs.tabs.map(
    (tab) => `[${JSON.stringify(tab.id)},`,
  );
  for (const tab of ws.wsTabs.tabs) {
    if (!tab.unread) continue;
    const route = retainedWorkspaceRoute(tab.route);
    if (!route) continue;
    const key = retainedPanelKey(tab.id, route);
    routes.set(key, route);
    preloadKeys.push(key);
  }
  if (current && currentRoute) routes.set(current, currentRoute);
  return {
    current,
    preloadKeys,
    retain: (key: string) =>
      !key.startsWith('[') ||
      tabPrefixes.some((prefix) => key.startsWith(prefix)),
    render: (key: string, active: boolean) => {
      const route = routes.get(key);
      return (
        route && (
          <OverviewShortcutContext.Provider value={readOverviewShortcut(route)}>
            {renderRetainedWorkspace({
              key: route,
              active,
              inventoryProps,
              props,
              ws,
              openEquipment,
            })}
          </OverviewShortcutContext.Provider>
        )
      );
    },
  };
}

function buildWorkspacePages(
  props: AuthenticatedShellProps,
  ws: ReturnType<typeof useShellWorkspace>,
  openEquipment: (id: string) => void,
) {
  const { route, setPage, session, inv } = props;
  const { view, connected } = session;
  const inventoryProps = {
    profileId: view.profile_id,
    activationId: view.activation_id,
    connected,
    route,
    setPage,
    inv,
    reloadTick: ws.reloadTick,
    editRequest: ws.editRequest,
    linkedTarget: ws.linkedTarget,
    initialDevice: ws.initialDevice,
    navigateDevice: ws.navigateDevice,
  };
  return {
    inventory: renderInventory(inventoryProps),
    events: renderEvents(
      props,
      openEquipment,
      ws.eventsDeviceId,
      ws.eventTarget,
    ),
    ...renderSidePages(props, ws, openEquipment),
    workspaceCache: buildWorkspaceCache(
      props,
      ws,
      inventoryProps,
      openEquipment,
    ),
  };
}

function buildDesktopProps(
  props: AuthenticatedShellProps,
  ws: ReturnType<typeof useShellWorkspace>,
  open: (title: string) => void,
  close: () => void,
  openEquipment: (id: string) => void,
) {
  const { theme, route, setPage, session, inv, brand, perform } = props;
  const { view, connected, busy, error, dialog } = session;
  const workspacePages = buildWorkspacePages(props, ws, openEquipment);
  const company = (view.companies || []).find((c) => c.id === view.profile_id);
  const hasDevices =
    inv.inventoryState.key === inv.contextPair && inv.inventoryState.total > 0;
  return {
    onRoot: props.setRoot,
    secondaryWindow: ws.secondary.isSecondary,
    workspaceNotice: ws.controller.notice,
    inventoryDetailOpen: inv.inventoryDetail,
    openEquipment,
    inventoryHasDevices: hasDevices,
    overview: (
      <OverviewPage
        profile={view.profile_id}
        activation={view.activation_id}
        connected={connected}
      />
    ),
    ...workspacePages,
    settingsTab: ws.settingsTab,
    onSettingsTab: ws.openSettingsTab,
    addEquipment: () => setPage('adicionar'),
    page: route,
    navigate: createDesktopNavigator(props, close),
    brand: {
      ...brand.savedBrand,
      name: brand.savedBrand.name || company?.name || '',
    },
    savedBrand: brand.savedBrand,
    brandError: brand.brandError,
    retryBrand: () => brand.retryBrand((n) => n + 1),
    saveBrand: createBrandSaver(view, brand, perform),
    account: view.name,
    theme,
    setTheme: (next: string) => void perform(() => access.setTheme(next)),
    connected,
    busy,
    companies: view.companies || [],
    companyAccess: view.company_access,
    activeProfile: view.profile_id,
    create: () => open('Nova empresa'),
    enter: (id: string) =>
      void perform(
        () => access.selectCompany(id),
        () => setPage('overview'),
      ),
    loginCompany: (
      id: string,
      name: string,
      password: string,
      remember: boolean,
    ) =>
      perform(
        () => collectorAPI.loginCompany(id, name, password, remember),
        () => setPage('overview'),
        true,
        'login',
      ),
    security: () => open('Segurança'),
    changePassword: (current: string, next: string) =>
      perform(
        () => access.changePassword(current, next),
        undefined,
        true,
        'password',
      ),
    passwordError: route === 'settings' && !dialog ? error : '',
    passwordErrorKind: session.errorKind,
    logout: () => open('Sair desta instalação?'),
    unavailable: (name: string) => open(name + ' indisponível'),
    error: dialog || route === 'settings' ? '' : error,
  };
}

function workspaceProviderValue(ws: ReturnType<typeof useShellWorkspace>) {
  return {
    isSecondaryWindow: ws.secondary.isSecondary,
    openInNewTab: ws.wsTabs.openTab,
    openInNewWindow: (r: string) => void ws.controller.openInNewWindow(r),
    openRoute: ws.navigateWorkspaceRoute,
    openDeviceContextMenu: (
      target: Parameters<typeof ws.controller.openDeviceContextMenu>[0],
      x: number,
      y: number,
    ) => {
      const resolved = ws.resolveDeviceTarget(target.id);
      ws.controller.openDeviceContextMenu(
        resolved
          ? {
              ...resolved,
              ...target,
              role: target.role || resolved.role,
              address: target.address || resolved.address,
            }
          : target,
        x,
        y,
      );
    },
    openSessionContextMenu: ws.controller.openSessionContextMenu,
    openNavContextMenu: ws.controller.openNavContextMenu,
    registerDeviceLabel: ws.registerDeviceLabel,
    registerDeviceTargets: ws.registerDeviceTargets,
    resolveDeviceTarget: ws.resolveDeviceTarget,
    openAI: ws.openAI,
    trashedCount: ws.controller.trashedCount,
    setTrashedCount: ws.controller.setTrashedCount,
  };
}

function AuthenticatedContent(props: AuthenticatedShellProps) {
  const { setPage, session, inv, perform } = props;
  const ws = useShellWorkspace(props);
  const open = (title: string) => {
    if (session.securityLockedRef.current) return;
    session.bumpSurface();
    session.setError('');
    session.setDialog(title);
  };
  const close = () => open('');
  const openEquipment = useCallback(
    (id: string) => {
      inv.selectInventory(id);
      setPage('equipment');
    },
    [inv, setPage],
  );
  const desktopProps = buildDesktopProps(props, ws, open, close, openEquipment);
  const tabBar = (
    <WorkspaceTabBar
      tabs={ws.wsTabs.tabs}
      activeIndex={ws.wsTabs.activeIndex}
      closedCount={ws.wsTabs.closedCount}
      onSelect={ws.wsTabs.selectTab}
      onClose={ws.wsTabs.closeTab}
      onCloseOthers={ws.wsTabs.closeOtherTabs}
      onReopenClosed={ws.wsTabs.reopenClosedTab}
      onMoveToWindow={(idx) => {
        const tab = ws.wsTabs.tabs[idx];
        if (!tab) return;
        ws.wsTabs.closeTab(idx);
        void ws.controller.openInNewWindow(tab.route);
      }}
    />
  );

  return (
    <WorkspaceContext.Provider value={workspaceProviderValue(ws)}>
      <NavigationGuard.Provider value={props.registerNavigationGuard}>
        <ConsoleWorkspace
          key={inv.navigationPair}
          scope={{
            profile: props.session.view.profile_id,
            activation: props.session.view.activation_id,
          }}
          theme={props.theme}
          selected={inv.inventoryDetail ? inv.inventoryTarget.id : ''}
        >
          <CollectorProvider
            account={session.view.name}
            doc={props.root?.ownerDocument}
            technician={session.view.collector_role === 'technician'}
            settings={props.route === 'settings'}
            onContact={session.acceptCollectorPulse}
          >
            <Desktop
              {...desktopProps}
              tabBar={tabBar}
              workspaceToast={ws.wsTabs.toast}
            >
              <AuthenticatedOverlays
                session={session}
                perform={perform}
                close={close}
                setPage={setPage}
              />
              {ws.controller.renderOverlays()}
            </Desktop>
          </CollectorProvider>
        </ConsoleWorkspace>
      </NavigationGuard.Provider>
    </WorkspaceContext.Provider>
  );
}
