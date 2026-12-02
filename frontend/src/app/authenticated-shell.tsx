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
import { Equipment } from './pages/equipment';
import { EventsPage } from './pages/events-page';
import { CollectorHealthPage } from '../features/monitoring/collector-health-page';
import type { EventsSubPage } from './navigation-controls';
import { useEquipmentOperations } from '../features/equipment/equipment-operations';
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
import type { SessionRouteTarget } from '../features/equipment/session-navigation';
import { ConsoleWorkspace } from './console-workspace';
import { NativeConsole } from './native-console';
import { CollectorProvider } from '../features/access/collector/collector-provider';
import { collectorAPI } from '../platform/wails/collector';

function renderInventory(p: {
  brandKey: string;
  profileId: string;
  activationId: string;
  connected: boolean;
  route: RouteName;
  setPage: (page: Page) => void;
  inv: ReturnType<typeof useInventoryNavigation>;
  reloadTick: number;
  editRequest?: { id: string; seq: number };
}) {
  const {
    brandKey,
    profileId,
    activationId,
    connected,
    route,
    setPage,
    inv,
    reloadTick,
    editRequest,
  } = p;
  return (
    <Equipment
      key={brandKey}
      profile={profileId}
      activation={activationId}
      connected={connected}
      primaryInHeader
      credentialsPage={route === 'credentials'}
      groupsPage={route === 'grupos'}
      trashPage={route === 'lixeira'}
      pppPage={route === 'pppoe'}
      addPage={route === 'adicionar'}
      reloadTick={reloadTick}
      editRequest={editRequest}
      onAdd={() => setPage('adicionar')}
      onAddBack={() => setPage('equipment')}
      targetID={
        inv.inventoryTarget.key === inv.contextPair
          ? inv.inventoryTarget.id
          : undefined
      }
      onSelect={inv.selectInventory}
      onDetailChange={inv.setInventoryDetail}
      onBackReady={inv.registerDetailBack}
      onBlockedChange={inv.setInventoryBlocked}
      onTotal={inv.reportInventory}
    />
  );
}
function renderEvents(
  props: AuthenticatedShellProps,
  openEquipment: (id: string) => void,
  initialDeviceId: string,
) {
  if (props.route !== 'events') return undefined;
  const { view, connected } = props.session;
  return (
    <EventsPage
      key={`${view.profile_id}|${view.activation_id}`}
      profile={view.profile_id}
      activation={view.activation_id}
      connected={connected}
      sub={props.eventsSub}
      openEquipment={openEquipment}
      initialDeviceId={initialDeviceId || undefined}
    />
  );
}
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
type AuthenticatedShellProps = {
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
  operations: ReturnType<typeof useEquipmentOperations>;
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
function createWorkspaceRouteNavigator(props: AuthenticatedShellProps) {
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
    if (parsed.deviceId) {
      inv.selectInventory(parsed.deviceId);
      setPage('equipment');
      return;
    }
    if (inv.inventoryDetail) inv.detailBack.current?.();
    inv.selectInventory('');
    setPage(parsed.page);
  };
}

function useShellWorkspace(props: AuthenticatedShellProps) {
  const { route, setPage, session, inv } = props;
  const { view, connected } = session;
  const [secondary] = useState(() => detectSecondaryWindow());
  const secondaryApplied = useRef(false);
  const [reloadTick, setReloadTick] = useState(0);
  const [editRequest, setEditRequest] = useState<{ id: string; seq: number }>();
  const [deviceLabels, setDeviceLabels] = useState<Record<string, string>>({});
  const [eventsDeviceId, setEventsDeviceId] = useState('');
  const openDeviceEvents = (id: string) => {
    setEventsDeviceId(id);
    props.setEventsSub('general');
    setPage('events');
  };
  const registerDeviceLabel = useCallback((id: string, name: string) => {
    if (id && name)
      setDeviceLabels((prev) =>
        prev[id] === name ? prev : { ...prev, [id]: name },
      );
  }, []);
  const navigateWorkspaceRoute = useCallback(
    (rawRoute: string) => createWorkspaceRouteNavigator(props)(rawRoute),
    [props],
  );

  useEffect(() => {
    if (
      !secondary.isSecondary ||
      secondaryApplied.current ||
      !view.authenticated ||
      !view.profile_id
    )
      return;
    secondaryApplied.current = true;
    navigateWorkspaceRoute(secondary.initialRoute);
  }, [
    secondary.isSecondary,
    secondary.initialRoute,
    view.authenticated,
    view.profile_id,
    navigateWorkspaceRoute,
  ]);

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
    sessionLogin: props.selectedSession?.login,
    sessionDevice: props.selectedSession?.device,
    sessionObservation: props.selectedSession?.observation,
  });
  const currentLabel = workspaceRouteLabel(currentRoute, deviceLabels);

  useEffect(() => {
    if (secondary.isSecondary && view.authenticated) {
      void workspaceAPI.setWindowTitle(`${currentLabel} — InfraNet`);
    }
  }, [secondary.isSecondary, view.authenticated, currentLabel]);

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
    reloadTick,
    editRequest,
    eventsDeviceId,
    openDeviceEvents,
    registerDeviceLabel,
    wsTabs,
    controller,
  };
}

function buildDesktopProps(
  props: AuthenticatedShellProps,
  ws: ReturnType<typeof useShellWorkspace>,
  open: (title: string) => void,
  close: () => void,
  openEquipment: (id: string) => void,
) {
  const { theme, route, setPage, session, inv, brand, operations, perform } =
    props;
  const { view, connected, busy, error, dialog } = session;
  const company = (view.companies || []).find((c) => c.id === view.profile_id);
  const hasDevices =
    inv.inventoryState.key === inv.contextPair && inv.inventoryState.total > 0;
  return {
    onRoot: props.setRoot,
    secondaryWindow: ws.secondary.isSecondary,
    workspaceNotice: ws.controller.notice,
    operations,
    inventoryDetailOpen: inv.inventoryDetail,
    openEquipment,
    inventoryHasDevices: hasDevices,
    inventory: renderInventory({
      brandKey: brand.brandKey,
      profileId: view.profile_id,
      activationId: view.activation_id,
      connected,
      route,
      setPage,
      inv,
      reloadTick: ws.reloadTick,
      editRequest: ws.editRequest,
    }),
    events: renderEvents(props, openEquipment, ws.eventsDeviceId),
    collectorHealth:
      route === 'saude' ? (
        <CollectorHealthPage
          onBack={() => setPage('settings')}
          openEquipment={openEquipment}
          openDeviceEvents={ws.openDeviceEvents}
        />
      ) : undefined,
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
            technician={session.view.collector_role === 'technician'}
            settings={props.route === 'settings'}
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
