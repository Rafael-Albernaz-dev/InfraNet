import { useContext, useMemo, useState } from 'react';
import {
  SessionRoute,
  type SessionRouteTarget,
} from '../features/equipment/session-navigation';
import type { AuthenticatedShellProps } from './authenticated-shell';
import { useScreenActive } from '../shared/screen-visibility';
import { NavigationControlsContext } from './navigation-controls';
import { PPPMenuSession } from './pages/pppoe-with-link';
import type { parseWorkspaceRoute } from './workspace-route';

export function RetainedSessionPanel(p: {
  props: AuthenticatedShellProps;
  session: NonNullable<ReturnType<typeof parseWorkspaceRoute>['session']>;
  openEquipment: (id: string) => void;
  active: boolean;
}) {
  const parentSession = useContext(SessionRoute);
  const nav = useContext(NavigationControlsContext);
  const { view } = p.props.session;
  const fallbackTarget = useMemo(
    () => ({
      device: p.session.device || '',
      observation: p.session.observation || '',
      row: '',
      login: p.session.login,
      originPPP: true,
      tab: p.session.tab,
    }),
    [p.session.device, p.session.observation, p.session.login, p.session.tab],
  );
  const active = useScreenActive() && p.active;
  const target = useOwnedSessionTarget(
    fallbackTarget,
    active ? parentSession?.target : undefined,
  );
  const sessionValue = useMemo(
    () => ({
      active: true,
      target,
      open: (next: Parameters<NonNullable<typeof parentSession>['open']>[0]) =>
        parentSession?.open(next),
      back: () => parentSession?.back(),
      leave: () => parentSession?.leave(),
    }),
    [target, parentSession],
  );
  // The route omits the Summary tab. A hidden session must not follow the tab
  // of the visible one, since every change remounts and reads the tab again.
  const ownTab = p.session.tab ?? 'information';
  return (
    <SessionRoute.Provider value={sessionValue}>
      <PPPMenuSession
        profile={view.profile_id}
        activation={view.activation_id}
        openEquipment={p.openEquipment}
        sessionTab={active ? nav?.sessionTab : ownTab}
        onSessionTabChange={active ? nav?.setSessionTab : undefined}
      />
    </SessionRoute.Provider>
  );
}

function useOwnedSessionTarget(
  fallback: SessionRouteTarget,
  selected?: SessionRouteTarget,
) {
  const [owned, setOwned] = useState<SessionRouteTarget>();
  const matches =
    selected?.device === fallback.device &&
    selected.login === fallback.login &&
    selected.observation === fallback.observation;
  if (matches && selected.row) {
    if (owned !== selected) setOwned(selected);
    return selected;
  }
  if (owned?.observation === fallback.observation) return owned;
  return matches ? selected : fallback;
}
