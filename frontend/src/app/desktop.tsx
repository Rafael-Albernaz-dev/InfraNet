import { useDesktopSession } from './desktop-session';
import { PPPMenuProvider } from '../features/pppoe/ppp-menu-provider';
import { useCallback, useState } from 'react';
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
import { DetailTitle, type DetailTitleValue } from '../shared/ui/DetailTitle';
import { ErrorBoundary } from '../shared/ui/ErrorBoundary';
import { DialogHost } from '../shared/ui/dialog-host';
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
function DesktopMain({ route, p }: { route: RouteName; p: DesktopProps }) {
  if (route === 'overview') return <h1>Visão geral</h1>;
  if (route === 'settings') return <Settings p={p} />;
  if (route === 'events') return p.events;
  return p.inventory;
}
export function Desktop(
  p: DesktopProps & { onRoot?: (root: HTMLDivElement | null) => void },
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
  const route = session.active ? 'sessao' : normalizeRoute(p.page);
  const [detail, setDetailTitle] = useState<DetailTitleValue>('');
  const trail = typeof detail === 'string' ? undefined : detail;
  const detailTitle = typeof detail === 'string' ? detail : detail.title;
  const [expandRequest, setExpandRequest] = useState(0);
  const navigationProps = {
    ...p,
    navigate: (page: Page) => {
      const next = normalizeRoute(page);
      if (next === 'equipment' || next === 'credentials' || next === 'grupos')
        setExpandRequest((n) => n + 1);
      p.navigate(page);
    },
  };
  return (
    <PPPMenuProvider navigate={() => navigationProps.navigate('pppoe')}>
      <SessionRoute.Provider value={session}>
        <DialogHost value={host}>
          <DetailTitle value={setDetailTitle}>
            <div
              ref={attachRoot}
              className="app"
              data-route={route}
              data-theme={p.theme}
            >
              {route === 'companies' ? (
                <div className="col">
                  <main>
                    <ErrorBoundary screen={route}>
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
              ) : (
                <>
                  <Sidebar
                    key={route}
                    p={navigationProps}
                    route={route}
                    expandRequest={expandRequest}
                    detailTitle={detailTitle}
                    trail={trail}
                  />
                  <div className="col">
                    <Topbar
                      p={navigationProps}
                      route={route}
                      detailTitle={detailTitle}
                      trail={trail}
                    />
                    <main>
                      <ErrorBoundary screen={route} resetKey={route}>
                        <DesktopMain route={route} p={p} />
                      </ErrorBoundary>
                      {p.error && <p role="alert">{p.error}</p>}
                      <Statusbar connected={p.connected} />
                    </main>
                  </div>
                </>
              )}
              <ErrorBoundary screen={route} resetKey={route}>
                {p.children}
              </ErrorBoundary>
            </div>
          </DetailTitle>
        </DialogHost>
      </SessionRoute.Provider>
    </PPPMenuProvider>
  );
}
