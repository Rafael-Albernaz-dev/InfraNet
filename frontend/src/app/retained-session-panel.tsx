import { useContext, useMemo } from 'react';
import { SessionRoute } from '../features/equipment/session-navigation';
import type { AuthenticatedShellProps } from './authenticated-shell';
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
  const target =
    p.active && parentSession?.target ? parentSession.target : fallbackTarget;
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
  return (
    <SessionRoute.Provider value={sessionValue}>
      <PPPMenuSession
        profile={view.profile_id}
        activation={view.activation_id}
        openEquipment={p.openEquipment}
        sessionTab={p.active ? nav?.sessionTab : p.session.tab}
        onSessionTabChange={p.active ? nav?.setSessionTab : undefined}
      />
    </SessionRoute.Provider>
  );
}
