import type { Device } from '../features/equipment/equipment-api';
import { useCallback, useContext, useEffect, useRef, useState } from 'react';
import type { AuthenticatedShellProps } from './authenticated-shell';
import { useDeviceEventsLink, useSettingsTabState } from './shell-side-pages';
import {
  NavigationControlsContext,
  type NavigationControls,
} from './navigation-controls';
import { workspaceAPI } from '../platform/wails/presentation';
import type { DeviceContextTarget } from '../shared/workspace-context';
import {
  detectSecondaryWindow,
  formatWorkspaceRoute,
  parseWorkspaceRoute,
  workspaceRouteLabel,
} from './workspace-route';
import { useWorkspaceTabs } from './use-workspace-tabs';
import { useWorkspaceController } from './workspace-controller';
import type { LinkedSessionTarget } from '../features/equipment/session-navigation';
import type { SettingsTab } from '../features/access/settings-tabs';

function createWorkspaceRouteNavigator(
  props: AuthenticatedShellProps,
  setSettingsTab: (tab: SettingsTab) => void,
  nav: NavigationControls | undefined,
  setAIScope: (scope: string) => void,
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
        tab: parsed.session.tab,
      });
      return;
    }
    leaveSession();
    if (parsed.eventsSub) setEventsSub(parsed.eventsSub);
    if (parsed.settingsTab) setSettingsTab(parsed.settingsTab);
    if (parsed.pppScreen) nav?.setPPPScreen(parsed.pppScreen);
    if (parsed.aiScope !== undefined) setAIScope(parsed.aiScope);
    if (parsed.deviceId) {
      nav?.setSheetTab(parsed.sheetTab || 'Resumo', parsed.sheetSubTab || '');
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
  setSheetTab?: (tab: string, sub?: string) => void,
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
      if (id) setSheetTab?.(target ? 'PPP' : 'Resumo', '');
      selectInventory(id);
      setLinked(id ? { scope: contextPair, target, device } : undefined);
      setPage('equipment');
    },
    [contextPair, selectInventory, setPage, setSheetTab],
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

function useDeviceTargetRegistry() {
  const [deviceLabels, setDeviceLabels] = useState<Record<string, string>>({});
  const deviceTargetsRef = useRef<Record<string, DeviceContextTarget>>({});
  const registerDeviceLabel = useCallback((id: string, name: string) => {
    if (id && name) {
      setDeviceLabels((prev) =>
        prev[id] === name ? prev : { ...prev, [id]: name },
      );
    }
  }, []);
  const registerDeviceTargets = useCallback(
    (targets: DeviceContextTarget[]) => {
      if (!targets.length) return;
      const next = { ...deviceTargetsRef.current };
      let labelUpdates: Record<string, string> | undefined;
      for (const t of targets) {
        next[t.id] = t;
        if (t.name && deviceLabels[t.id] !== t.name) {
          labelUpdates = labelUpdates || {};
          labelUpdates[t.id] = t.name;
        }
      }
      deviceTargetsRef.current = next;
      if (labelUpdates)
        setDeviceLabels((prev) => ({ ...prev, ...labelUpdates }));
    },
    [deviceLabels],
  );
  const resolveDeviceTarget = useCallback(
    (id: string) => deviceTargetsRef.current[id],
    [],
  );
  return {
    deviceLabels,
    registerDeviceLabel,
    registerDeviceTargets,
    resolveDeviceTarget,
  };
}

export function useShellWorkspace(props: AuthenticatedShellProps) {
  const { route, setPage, session, inv } = props;
  const { view, connected } = session;
  const nav = useContext(NavigationControlsContext);
  const [secondary] = useState(() => detectSecondaryWindow());
  const [reloadTick, setReloadTick] = useState(0);
  const [editRequest, setEditRequest] = useState<{ id: string; seq: number }>();
  const [aiScope, setAIScope] = useState('');
  const settings = useSettingsTabState(route, setPage);
  const opening = useWorkspaceDeviceOpening(inv, setPage, nav?.setSheetTab);
  const targets = useDeviceTargetRegistry();
  const { eventsDeviceId, openDeviceEvents } = useDeviceEventsLink(props);
  const navigateWorkspaceRoute = useCallback(
    (rawRoute: string) =>
      createWorkspaceRouteNavigator(
        props,
        settings.setSettingsTab,
        nav,
        setAIScope,
      )(rawRoute),
    [props, settings.setSettingsTab, nav],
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
    sheetTab: nav?.sheetTab,
    sheetSubTab: nav?.sheetSubTab,
    aiScope,
    eventsSub: props.eventsSub,
    settingsTab: settings.settingsTab,
    pppScreen: nav?.pppScreen,
    sessionLogin: props.selectedSession?.login,
    sessionDevice: props.selectedSession?.device,
    sessionObservation: props.selectedSession?.observation,
    sessionTab: nav?.sessionTab,
  });
  const currentLabel = workspaceRouteLabel(currentRoute, targets.deviceLabels);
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
  const openAI = useCallback(
    (scope = '') => {
      setAIScope(scope);
      setPage('ai');
    },
    [setPage],
  );
  const controller = useWorkspaceController({
    profile: view.profile_id,
    activation: view.activation_id,
    connected,
    authenticated: view.authenticated,
    isSecondaryWindow: secondary.isSecondary,
    openRoute: navigateWorkspaceRoute,
    openInNewTab: wsTabs.openTab,
    openAI,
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
    navigateWorkspaceRoute,
    deviceId: activeDeviceId,
    ...opening,
    reloadTick,
    editRequest,
    eventsDeviceId,
    openDeviceEvents,
    ...targets,
    wsTabs,
    controller,
    aiScope,
    setAIScope,
    openAI,
    settingsTab: settings.settingsTab,
    openSettingsTab: settings.openSettingsTab,
  };
}
