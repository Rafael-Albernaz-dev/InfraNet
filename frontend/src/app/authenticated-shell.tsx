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
import type { EventsSubPage } from './navigation-controls';
import { useEquipmentOperations } from '../features/equipment/equipment-operations';
import type { useInventoryNavigation } from '../features/inventory/inventory-navigation';
import type { NavigationAttempt } from '../shared/navigation-guard';
import { NavigationGuard } from '../shared/navigation-guard';
import { access } from '../platform/wails/presentation';
import { ConsoleWorkspace } from './console-workspace';

function renderInventory(
  brandKey: string,
  profileId: string,
  activationId: string,
  connected: boolean,
  route: RouteName,
  setPage: (page: Page) => void,
  inv: ReturnType<typeof useInventoryNavigation>,
) {
  return (
    <Equipment
      key={brandKey}
      profile={profileId}
      activation={activationId}
      connected={connected}

      primaryInHeader
      credentialsPage={route === 'credentials'}
      groupsPage={route === 'grupos'}
      pppPage={route === 'pppoe'}
      addPage={route === 'adicionar'}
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
function AuthenticatedContent(props: AuthenticatedShellProps) {
  const { theme, route, setPage, session, inv, brand, operations, perform } =
    props;
  const { view, connected, busy, error, dialog } = session;
  const company = (view.companies || []).find((c) => c.id === view.profile_id);
  const open = (title: string) => {
    if (session.securityLockedRef.current) return;
    session.bumpSurface();
    session.setError('');
    session.setDialog(title);
  };
  const close = () => open('');
  const openEquipment = (id: string) => {
    inv.selectInventory(id);
    setPage('equipment');
  };
  const hasDevices =
    inv.inventoryState.key === inv.contextPair && inv.inventoryState.total > 0;
  return (
    <NavigationGuard.Provider value={props.registerNavigationGuard}>
      <ConsoleWorkspace
        key={inv.contextPair}
        viewWindow={props.root?.ownerDocument.defaultView}
        scope={{ profile: view.profile_id, activation: view.activation_id }}
        theme={theme}
        selected={inv.inventoryDetail ? inv.inventoryTarget.id : ''}
        openEquipment={openEquipment}
      >
        <Desktop
          onRoot={props.setRoot}
          operations={operations}
          inventoryDetailOpen={inv.inventoryDetail}
          openEquipment={openEquipment}
          inventoryHasDevices={hasDevices}
          inventory={renderInventory(
            brand.brandKey,
            view.profile_id,
            view.activation_id,
            connected,
            route,
            setPage,
            inv,
          )}
          events={renderEvents(props, openEquipment)}
          addEquipment={() => setPage('adicionar')}
          page={route}
          navigate={createDesktopNavigator(props, close)}
          brand={{
            ...brand.savedBrand,
            name: brand.savedBrand.name || company?.name || '',
          }}
          savedBrand={brand.savedBrand}
          brandError={brand.brandError}
          retryBrand={() => brand.retryBrand((n) => n + 1)}
          saveBrand={createBrandSaver(view, brand, perform)}
          account={view.name}
          theme={theme}
          setTheme={(next) => void perform(() => access.setTheme(next))}
          connected={connected}
          busy={busy}
          companies={view.companies || []}
          activeProfile={view.profile_id}
          create={() => open('Nova empresa')}
          enter={(id) =>
            void perform(
              () => access.selectCompany(id),
              () => setPage('overview'),
            )
          }
          security={() => open('Segurança')}
          changePassword={(current, next) =>
            perform(
              () => access.changePassword(current, next),
              undefined,
              true,
              'password',
            )
          }
          passwordError={route === 'settings' && !dialog ? error : ''}
          passwordErrorKind={session.errorKind}
          logout={() => open('Sair desta instalação?')}
          unavailable={(name) => open(name + ' indisponível')}
          error={dialog || route === 'settings' ? '' : error}
        >
          <AuthenticatedOverlays
            session={session}
            perform={perform}
            close={close}
            setPage={setPage}
          />
        </Desktop>
      </ConsoleWorkspace>
    </NavigationGuard.Provider>
  );
}
