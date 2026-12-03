import type { Device } from '../features/equipment/equipment-api';
import { useCallback, useEffect, useRef, useState } from 'react';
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
import type { SettingsTab } from '../features/access/settings-tabs';
import {
  renderEvents,
  renderInventory,
  renderRetainedWorkspace,
  retainedWorkspaceRoute,
} from './shell-workspace-pages';
import {
  renderSidePages,
  useDeviceEventsLink,
  useSettingsTabState,
} from './shell-side-pages';
import type { EventsSubPage } from './navigation-controls';
import type { useInventoryNavigation } from '../features/inventory/inventory-navigation';
import type { NavigationAttempt } from '../shared/navigation-guard';
import { NavigationGuard } from '../shared/navigation-guard';
import { access, workspaceAPI } from '../platform/wails/presentation';
import { WorkspaceContext } from '../shared/workspace-context';
import {
  detectSecondaryWindow,
  formatWorkspaceRoute,
  parseWorkspaceRoute,
  workspaceRouteLabel,
} from './workspace-route';
import { useWorkspaceTabs } from './use-workspace-tabs';
import { WorkspaceTabBar } from './workspace-tabs';
import { useWorkspaceController } from './workspace-controller';
import type {
  LinkedSessionTarget,
  SessionRouteTarget,
} from '../features/equipment/session-navigation';
import { ConsoleWorkspace } from './console-workspace';
import { NativeConsole } from './native-console';
import { CollectorProvider } from '../features/access/collector/collector-provider';
import { collectorAPI } from '../platform/wails/collector';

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
  const [secondary] = useState(detectSecondaryWindow);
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
      key={`${view.profile_id}|${view.activation_id}`}
      profile={view.profile_id}
      activation={view.activation_id}
      connected={connected}
      doc={props.root?.ownerDocument}
    >
      <TablePreferenceProvider
        profile={view.profile_id}
        activation={view.activation_id}
      >
        <AuthenticatedContent {...props} />
      </TablePreferenceProvider>
    </NetworkPulseProvider>
  );
}
function createWorkspaceRouteNavigator(
  props: AuthenticatedShellProps,
  setSettingsTab: (tab: SettingsTab) => void,
) {
  const { inv, setPage, openSession, leaveSession, setEventsSub } = props;
  return (rawRoute: string) => {
    const parsed = parseWorkspaceRoute(rawRoute);
    if (parsed.session) {
      openSession({
        device: parsed.session.device || '',
        observation: parsed.session.observation || '',
        row: '',
        login: parsed.session.login,
        originPPP: true,
      });
      return;
    }
    leaveSession();
    if (parsed.eventsSub) setEventsSub(parsed.eventsSub);
    if (parsed.settingsTab) setSettingsTab(parsed.settingsTab);
    if (parsed.deviceId) {
      inv.selectInventory(parsed.deviceId);
      setPage('equipment');
      return;
    }
    inv.selectInventory('');
    setPage(parsed.page);
  };
}

function useWorkspaceDeviceOpening(
  inv: AuthenticatedShellProps['inv'],
  setPage: AuthenticatedShellProps['setPage'],
) {
  const [linked, setLinked] = useState<{
    scope: string;
    target?: LinkedSessionTarget;
    device?: Device;
  }>();
  const selectInventory = inv.selectInventory;
  const contextPair = inv.contextPair;
  const navigateDevice = useCallback(
    (id: string, target?: LinkedSessionTarget, device?: Device) => {
      selectInventory(id);
      setLinked(id ? { scope: contextPair, target, device } : undefined);
      setPage('equipment');
    },
    [contextPair, selectInventory, setPage],
  );
  return {
    navigateDevice,
    linkedTarget: linked?.scope === contextPair ? linked.target : undefined,
    initialDevice: linked?.scope === contextPair ? linked.device : undefined,
  };
}

function useSecondaryWindowSync(
  secondary: { isSecondary: boolean; initialRoute: string },
  view: { authenticated: boolean; profile_id: string },
  currentLabel: string,
  navigateWorkspaceRoute: (rawRoute: string) => void,
) {
  const applied = useRef(false);
  useEffect(() => {
    if (
      !secondary.isSecondary ||
      applied.current ||
      !view.authenticated ||
      !view.profile_id
    )
      return;
    applied.current = true;
    navigateWorkspaceRoute(secondary.initialRoute);
  }, [
    secondary.isSecondary,
    secondary.initialRoute,
    view.authenticated,
    view.profile_id,
    navigateWorkspaceRoute,
  ]);
  useEffect(() => {
    if (secondary.isSecondary && view.authenticated) {
      void workspaceAPI.setWindowTitle(`${currentLabel} — InfraNet`);
    }
  }, [secondary.isSecondary, view.authenticated, currentLabel]);
}

function useShellWorkspace(props: AuthenticatedShellProps) {
  const { route, setPage, session, inv } = props;
  const { view, connected } = session;
  const [secondary] = useState(() => detectSecondaryWindow());
  const [reloadTick, setReloadTick] = useState(0);
  const [editRequest, setEditRequest] = useState<{ id: string; seq: number }>();
  const [aiScope, setAIScope] = useState('');
  const settings = useSettingsTabState(route, setPage);
  const opening = useWorkspaceDeviceOpening(inv, setPage);
  const [deviceLabels, setDeviceLabels] = useState<Record<string, string>>({});
  const { eventsDeviceId, openDeviceEvents } = useDeviceEventsLink(props);
  const registerDeviceLabel = useCallback((id: string, name: string) => {
    if (id && name)
      setDeviceLabels((prev) =>
        prev[id] === name ? prev : { ...prev, [id]: name },
      );
  }, []);
  const navigateWorkspaceRoute = useCallback(
    (rawRoute: string) =>
      createWorkspaceRouteNavigator(props, settings.setSettingsTab)(rawRoute),
    [props, settings.setSettingsTab],
  );

  const activeDeviceId =
    route === 'equipment' &&
    inv.inventoryTarget.key === inv.contextPair &&
    (inv.inventoryDetail || Boolean(inv.inventoryTarget.id))
      ? inv.inventoryTarget.id
      : '';
  const currentRoute = formatWorkspaceRoute({
    route,
    deviceId: activeDeviceId,
    eventsSub: props.eventsSub,
    settingsTab: settings.settingsTab,
    sessionLogin: props.selectedSession?.login,
    sessionDevice: props.selectedSession?.device,
    sessionObservation: props.selectedSession?.observation,
  });
  const currentLabel = workspaceRouteLabel(currentRoute, deviceLabels);
  useSecondaryWindowSync(secondary, view, currentLabel, navigateWorkspaceRoute);

  const doc = props.root?.ownerDocument;
  const wsTabs = useWorkspaceTabs({
    profileId: view.profile_id,
    currentRoute,
    currentLabel,
    isSecondary: secondary.isSecondary,
    authenticated: view.authenticated && route !== 'companies',
    navigateRoute: navigateWorkspaceRoute,
    doc,
  });

  const controller = useWorkspaceController({
    profile: view.profile_id,
    activation: view.activation_id,
    connected,
    authenticated: view.authenticated,
    isSecondaryWindow: secondary.isSecondary,
    openRoute: navigateWorkspaceRoute,
    openInNewTab: wsTabs.openTab,
    onMutated: () => setReloadTick((n) => n + 1),
    onEditDevice: (id) => {
      inv.selectInventory(id);
      setPage('equipment');
      setEditRequest((prev) => ({ id, seq: (prev?.seq ?? 0) + 1 }));
    },
    doc,
  });

  return {
    secondary,
    currentRoute,
    deviceId: activeDeviceId,
    ...opening,
    reloadTick,
    editRequest,
    eventsDeviceId,
    openDeviceEvents,
    registerDeviceLabel,
    wsTabs,
    controller,
    aiScope,
    setAIScope,
    settingsTab: settings.settingsTab,
    openSettingsTab: settings.openSettingsTab,
  };
}

function buildWorkspacePages(
  props: AuthenticatedShellProps,
  ws: ReturnType<typeof useShellWorkspace>,
  openEquipment: (id: string) => void,
) {
  const { route, setPage, session, inv, brand } = props;
  const { view, connected } = session;
  const inventoryProps = {
    brandKey: brand.brandKey,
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
    events: renderEvents(props, openEquipment, ws.eventsDeviceId),
    ...renderSidePages(props, ws, openEquipment),
    workspaceCache: {
      current: retainedWorkspaceRoute(
        props.selectedSession?.inSheet
          ? formatWorkspaceRoute({
              route,
              deviceId: ws.deviceId,
              eventsSub: props.eventsSub,
            })
          : ws.currentRoute,
      ),
      render: (key: string, active: boolean) =>
        renderRetainedWorkspace({
          key,
          active,
          inventoryProps,
          props,
          ws,
          openEquipment,
        }),
    },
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
    <WorkspaceContext.Provider
      value={{
        isSecondaryWindow: ws.secondary.isSecondary,
        openInNewTab: ws.wsTabs.openTab,
        openInNewWindow: (r) => void ws.controller.openInNewWindow(r),
        openDeviceContextMenu: ws.controller.openDeviceContextMenu,
        openSessionContextMenu: ws.controller.openSessionContextMenu,
        registerDeviceLabel: ws.registerDeviceLabel,
        openAI: (scope = '') => {
          ws.setAIScope(scope);
          setPage('ai');
        },
        trashedCount: ws.controller.trashedCount,
        setTrashedCount: ws.controller.setTrashedCount,
      }}
    >
      <NavigationGuard.Provider value={props.registerNavigationGuard}>
        <ConsoleWorkspace
          key={inv.contextPair}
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
            <Desktop {...desktopProps} tabBar={tabBar}>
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
