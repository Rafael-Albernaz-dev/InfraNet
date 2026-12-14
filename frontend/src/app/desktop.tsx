import { useDesktopSession } from './desktop-session';
import { PPPMenuProvider } from '../features/pppoe/ppp-menu-provider';
import { useCallback, useContext, useState } from 'react';
import { NavigationControlsContext } from './navigation-controls';
import type {
  DesktopProps,
  Page,
  RouteName,
} from '../features/access/desktop-model';
import { normalizeRoute } from '../features/access/desktop-model';
import { CompanyList, Settings } from './desktop-pages';
import { Sidebar, Topbar } from './desktop-shell';
import { SessionRoute } from '../features/equipment/session-navigation';
import { Button } from '../shared/ui/Button';
import {
  DetailTitle,
  type DetailTitleValue,
  type DetailTrail,
} from '../shared/ui/DetailTitle';
import { RetainedPanels } from '../shared/ui/RetainedPanels';
import { ErrorBoundary } from '../shared/ui/ErrorBoundary';
import { DialogHost } from '../shared/ui/dialog-host';
import {
  collectorClock,
  useCollector,
} from '../features/access/collector/collector-context';
export { Logo } from './desktop-controls';
export type {
  Branding,
  Company,
  DesktopProps,
  Device,
  Operations,
  Page,
  RouteName,
} from '../features/access/desktop-model';
export { Button } from '../shared/ui/Button';
export { Dialog } from '../shared/ui/Dialog';

export function Statusbar({
  connected,
}: {
  connected: boolean;
  access?: boolean;
  network?: string;
  lastQuery?: string;
  toggleTheme?: () => void;
  theme?: string;
}) {
  return connected ? (
    <span className="sr-only" role="status">
      Serviço ativo
    </span>
  ) : (
    <p role="status" className="note">
      Reconectando ao serviço
    </p>
  );
}
function DesktopMain({
  route,
  p,
}: {
  route: RouteName;
  p: DesktopWorkspaceProps;
}) {
  if (route === 'overview') return p.overview ?? <h1>Visão geral</h1>;
  if (route === 'settings' || route === 'saude') return <Settings p={p} />;
  if (route === 'events') return p.events;
  if (route === 'ai') return p.ai;
  return p.inventory;
}
function CompanyShell({ p }: { p: DesktopProps }) {
  return (
    <div className="col">
      <main>
        <ErrorBoundary screen="companies">
          <CompanyList p={p} />
        </ErrorBoundary>
      </main>
      <div className="tema" role="group" aria-label="Tema">
        <Button
          aria-pressed={p.theme !== 'dark'}
          onClick={() => p.setTheme('light')}
        >
          Claro
        </Button>
        <Button
          aria-pressed={p.theme === 'dark'}
          onClick={() => p.setTheme('dark')}
        >
          Escuro
        </Button>
      </div>
    </div>
  );
}
type DesktopWorkspaceCache = {
  current?: string;
  preloadKeys?: string[];
  retain?: (key: string) => boolean;
  render: (key: string, active: boolean) => React.ReactNode;
};

type DesktopWorkspaceProps = DesktopProps & {
  tabBar?: React.ReactNode;
  overview?: React.ReactNode;
  secondaryWindow?: boolean;
  workspaceNotice?: string;
  workspaceToast?: string;
  workspaceCache?: DesktopWorkspaceCache;
};

function DesktopContents({
  desktop,
  route,
}: {
  desktop: DesktopWorkspaceProps;
  route: RouteName;
}) {
  const cache = desktop.workspaceCache;
  const current = cache?.current;
  return (
    <>
      {cache && (
        <RetainedPanels
          current={current}
          preloadKeys={cache.preloadKeys}
          retain={cache.retain}
          limit={8}
          render={(key, active) => (
            <ErrorBoundary screen={key}>
              {cache.render(key, active)}
            </ErrorBoundary>
          )}
        />
      )}
      {!current && (
        <ErrorBoundary screen={route} resetKey={route}>
          <DesktopMain route={route} p={desktop} />
        </ErrorBoundary>
      )}
    </>
  );
}

function DesktopWorkspace(p: {
  desktop: DesktopWorkspaceProps;
  navigationProps: DesktopProps;
  route: RouteName;
  expandRequest: number;
  detailTitle: string;
  trail?: DetailTrail;
}) {
  const { desktop, navigationProps, route, expandRequest, detailTitle, trail } =
    p;
  return (
    <>
      {!desktop.secondaryWindow && (
        <Sidebar
          key={route}
          p={navigationProps}
          route={route}
          expandRequest={expandRequest}
          detailTitle={detailTitle}
          trail={trail}
        />
      )}
      <div className="col">
        <Topbar
          p={navigationProps}
          route={route}
          detailTitle={detailTitle}
          trail={trail}
          secondaryOnly={desktop.secondaryWindow}
        />
        <main>
          {!desktop.secondaryWindow && desktop.tabBar}
          {route !== 'equipment' && <CollectorOutageNotice />}
          {desktop.workspaceNotice && (
            <p className="muted" role="status">
              {desktop.workspaceNotice}
            </p>
          )}
          <DesktopContents desktop={desktop} route={route} />
          {desktop.error && <p role="alert">{desktop.error}</p>}
          <Statusbar connected={desktop.connected} />
        </main>
      </div>
    </>
  );
}

export function Desktop(
  p: DesktopWorkspaceProps & {
    onRoot?: (root: HTMLDivElement | null) => void;
  },
) {
  const session = useDesktopSession();
  const [host, setHost] = useState<HTMLDivElement | null>(null);
  const onRoot = p.onRoot;
  const attachRoot = useCallback(
    (node: HTMLDivElement | null) => {
      setHost(node);
      onRoot?.(node);
    },
    [onRoot],
  );
  const nav = useContext(NavigationControlsContext);
  const route =
    session.active && !session.target?.inSheet
      ? 'sessao'
      : normalizeRoute(p.page);
  const [detail, setDetailTitle] = useState<DetailTitleValue>('');
  const trail = typeof detail === 'string' ? undefined : detail;
  const detailTitle = typeof detail === 'string' ? detail : detail.title;
  const [expandRequest, setExpandRequest] = useState(0);
  const navigationProps = {
    ...p,
    navigate: (page: Page) => {
      const next = normalizeRoute(page);
      if (
        next === 'equipment' ||
        next === 'credentials' ||
        next === 'grupos' ||
        next === 'lixeira'
      )
        setExpandRequest((n) => n + 1);
      p.navigate(page);
    },
  };
  return (
    <PPPMenuProvider
      screen={nav?.pppScreen}
      onScreenChange={nav?.setPPPScreen}
      navigate={() => navigationProps.navigate('pppoe')}
      onHistory={() => {
        nav?.setEventsSub('drops');
        navigationProps.navigate('events');
      }}
    >
      <SessionRoute.Provider value={session}>
        <DialogHost value={host}>
          <DetailTitle value={setDetailTitle}>
            <div
              ref={attachRoot}
              className={p.secondaryWindow ? 'app secondary-window' : 'app'}
              data-route={route}
              data-theme={p.theme}
            >
              {route === 'companies' ? (
                <CompanyShell p={p} />
              ) : (
                <DesktopWorkspace
                  desktop={p}
                  navigationProps={navigationProps}
                  route={route}
                  expandRequest={expandRequest}
                  detailTitle={detailTitle}
                  trail={trail}
                />
              )}
              <ErrorBoundary screen={route} resetKey={route}>
                {p.children}
              </ErrorBoundary>
              {p.workspaceToast && (
                <div className="toast1210" role="status">
                  {p.workspaceToast}
                </div>
              )}
            </div>
          </DetailTitle>
        </DialogHost>
      </SessionRoute.Provider>
    </PPPMenuProvider>
  );
}

function CollectorOutageNotice() {
  const { status } = useCollector();
  if (!status.selected || status.connected) return null;
  const until = collectorClock(status.last_response);
  return (
    <p className="note" role="status">
      <span className="st-off">Coletor sem resposta desde {until}.</span> A
      lista mostra os dados recebidos até essa hora e não se atualiza. Este
      computador não coleta. Nenhuma queda é registrada por isso.
    </p>
  );
}
