import type { EventDestination } from '../shared/event-navigation';
import type { Device } from '../features/equipment/equipment-api';
import type { AuthenticatedShellProps } from './authenticated-shell';
import type { Page, RouteName } from '../features/access/desktop-model';
import type { useInventoryNavigation } from '../features/inventory/inventory-navigation';
import type { LinkedSessionTarget } from '../features/equipment/session-navigation';
import type { PPPMenuScreen } from './workspace-route';
import { Equipment } from './pages/equipment';
import { EventsPage } from './pages/events-page';
import { EventDetailPage } from './pages/event-detail-page';
import { EventLogContext } from './pages/event-log-context';
import { RetainedSessionPanel } from './retained-session-panel';
import { renderSidePages } from './shell-side-pages';
import { parseWorkspaceRoute } from './workspace-route';
import { PPPMenuNavigation } from '../features/pppoe/ppp-menu-navigation';

export function renderInventory(p: {
  profileId: string;
  activationId: string;
  connected: boolean;
  route: RouteName;
  setPage: (page: Page) => void;
  inv: ReturnType<typeof useInventoryNavigation>;
  reloadTick: number;
  editRequest?: { id: string; seq: number };
  retained?: {
    active: boolean;
    deviceId?: string;
    sheetTab?: string;
    sheetSubTab?: string;
    eventTarget?: EventDestination;
  };
  linkedTarget?: LinkedSessionTarget;
  navigateDevice?: (
    id: string,
    target?: LinkedSessionTarget,
    device?: Device,
  ) => void;
  initialDevice?: Device;
}) {
  const {
    profileId,
    activationId,
    connected,
    route,
    setPage,
    inv,
    reloadTick,
    editRequest,
  } = p;
  const authority = equipmentSurfaceAuthority(p);
  return (
    <EventLogContext.Provider value={p.retained?.eventTarget}>
      <Equipment
        key={inv.navigationPair}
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
        editRequest={p.retained?.active === false ? undefined : editRequest}
        onAdd={() => setPage('adicionar')}
        onAddBack={() => setPage('equipment')}
        retainedTab={p.retained?.sheetTab}
        retainedSubTab={p.retained?.sheetSubTab}
        retainedActive={p.retained?.active}
        {...authority}
        onTotal={inv.reportInventory}
      />
    </EventLogContext.Provider>
  );
}
function equipmentSurfaceAuthority(p: Parameters<typeof renderInventory>[0]) {
  const { inv, retained } = p;
  const targetID =
    retained?.deviceId ??
    (!retained && inv.inventoryTarget.key === inv.contextPair
      ? inv.inventoryTarget.id
      : undefined);
  const active = retained?.active !== false;
  const onSelect = retained ? p.navigateDevice : inv.selectInventory;
  return {
    targetID,
    workspaceOwned: Boolean(retained),
    initialDevice:
      p.initialDevice?.id === targetID ? p.initialDevice : undefined,
    linkedTarget:
      p.linkedTarget?.deviceID === targetID ? p.linkedTarget : undefined,
    onSelect: active ? onSelect : undefined,
    onDetailChange: active ? inv.setInventoryDetail : undefined,
    onBackReady: active ? inv.registerDetailBack : undefined,
    onBlockedChange: active ? inv.setInventoryBlocked : undefined,
  };
}

export function renderEvents(
  props: AuthenticatedShellProps,
  openEquipment: (id: string) => void,
  initialDeviceId: string,
  eventTarget?: EventDestination,
) {
  if (props.route !== 'events') return undefined;
  const { view, connected } = props.session;
  if (eventTarget)
    return (
      <EventDetailPage
        key={eventTarget.id}
        profile={view.profile_id}
        activation={view.activation_id}
        connected={connected}
        target={eventTarget}
      />
    );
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
export function renderRetainedWorkspace(p: {
  key: string;
  active: boolean;
  inventoryProps: Parameters<typeof renderInventory>[0];
  props: AuthenticatedShellProps;
  ws: Parameters<typeof renderSidePages>[1] & { eventsDeviceId: string };
  openEquipment: (id: string) => void;
}) {
  const {
    page,
    deviceId,
    sheetTab,
    sheetSubTab,
    eventsSub,
    eventTarget,
    pppScreen,
    session,
  } = parseWorkspaceRoute(p.key);
  if (page === 'sessao' && session?.device) {
    return (
      <RetainedSessionPanel
        props={p.props}
        session={session}
        openEquipment={p.openEquipment}
        active={p.active}
      />
    );
  }
  const props = { ...p.props, route: page };
  if (page === 'saude')
    return renderSidePages(props, p.ws, p.openEquipment).collectorHealth;
  if (page === 'events')
    return renderEvents(
      { ...props, eventsSub: eventsSub ?? 'general' },
      p.openEquipment,
      p.ws.eventsDeviceId,
      eventTarget,
    );
  const inv = renderInventory({
    ...p.inventoryProps,
    route: page,
    retained: {
      active: p.active,
      deviceId,
      sheetTab,
      sheetSubTab,
      eventTarget,
    },
  });
  if (page === 'pppoe' && pppScreen && !p.active) {
    return (
      <PPPMenuNavigation.Provider
        value={{ screen: pppScreen as PPPMenuScreen, setScreen: () => {} }}
      >
        {inv}
      </PPPMenuNavigation.Provider>
    );
  }
  return inv;
}
