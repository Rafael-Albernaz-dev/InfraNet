import { useContext, type ComponentProps, type ReactNode } from 'react';
import {
  PPPMenu as SessionsMenu,
  PPPMenuSession as SessionsMenuSession,
} from '../../features/pppoe/ppp-menu';
import { PPPoE as SessionsPPPoE } from '../../features/pppoe/pppoe';
import type { PPPoEProps } from '../../features/pppoe/pppoe';
import { PPPoESessionDetail as SessionDetail } from '../../features/pppoe/pppoe-session-screen';
import type { PPPoESessionDetailProps } from '../../features/pppoe/pppoe-session-props';
import { SessionLinkProvider } from '../../features/pppoe/session-link-slot';
import { RadioLinkPanel } from '../../features/radio/radio';
import { NavigationControlsContext } from '../navigation-controls';

// A aba Enlace da sessão mostra o rádio; a página liga o painel ao encaixe do PPPoE.
function WithRadioLink(p: { children: ReactNode }) {
  return (
    <SessionLinkProvider
      render={(link) => <RadioLinkPanel session {...link} />}
    >
      {p.children}
    </SessionLinkProvider>
  );
}

export function PPPoE(p: PPPoEProps) {
  const nav = useContext(NavigationControlsContext);
  return (
    <WithRadioLink>
      <SessionsPPPoE
        {...p}
        controlledDetailTab={p.controlledDetailTab ?? nav?.sessionTab}
        onDetailTabChange={p.onDetailTabChange ?? nav?.setSessionTab}
      />
    </WithRadioLink>
  );
}

export function PPPMenu(p: ComponentProps<typeof SessionsMenu>) {
  const nav = useContext(NavigationControlsContext);
  return (
    <WithRadioLink>
      <SessionsMenu
        {...p}
        sessionTab={p.sessionTab ?? nav?.sessionTab}
        onSessionTabChange={p.onSessionTabChange ?? nav?.setSessionTab}
      />
    </WithRadioLink>
  );
}

export function PPPMenuSession(p: ComponentProps<typeof SessionsMenuSession>) {
  const nav = useContext(NavigationControlsContext);
  return (
    <WithRadioLink>
      <SessionsMenuSession
        {...p}
        sessionTab={p.sessionTab ?? nav?.sessionTab}
        onSessionTabChange={p.onSessionTabChange ?? nav?.setSessionTab}
      />
    </WithRadioLink>
  );
}

export function PPPoESessionDetail(p: PPPoESessionDetailProps) {
  return (
    <WithRadioLink>
      <SessionDetail {...p} />
    </WithRadioLink>
  );
}
