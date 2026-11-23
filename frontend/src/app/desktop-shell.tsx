import { PPPMenuLinks } from '../features/pppoe/ppp-menu-links';
import { NetworkBadge } from '../features/equipment/network-pulse';
import { useEffect, useRef, useState } from 'react';
import { DesktopBreadcrumbs } from './desktop-breadcrumbs';
import type { DesktopProps, RouteName } from '../features/access/desktop-model';
import { DesktopProfileMenu } from './desktop-profile-menu';
import { Button } from '../shared/ui/Button';
import { ProductBrand } from '../shared/ui/ProductBrand';
import type { DetailTrail } from '../shared/ui/DetailTitle';
import { ShellIcon } from '../shared/ui/ShellIcon';
type SidebarProps = {
  p: DesktopProps;
  route: RouteName;
  expandRequest: number;
  detailTitle: string;
  trail?: DetailTrail;
};
export function Sidebar({
  p,
  route,
  expandRequest,
  detailTitle,
  trail,
}: SidebarProps) {
  const [closedAt, setClosedAt] = useState<{
    request: number;
    title: string;
  }>();
  const expanded =
    !trail &&
    ['equipment', 'credentials', 'grupos', 'adicionar'].includes(route) &&
    (!closedAt ||
      closedAt.request !== expandRequest ||
      closedAt.title !== detailTitle);
  const navigateTo = (event: React.MouseEvent, next: RouteName) => {
    event.preventDefault();
    p.navigate(next);
  };
  const company = p.companies.find((c) => c.id === p.activeProfile);
  return (
    <nav className="side" aria-label="Menu">
      <SidebarBrand connected={p.connected} />
      <a
        href="#empresas"
        className="emp"
        onClick={(e) => navigateTo(e, 'companies')}
      >
        {company?.name || 'Selecionar empresa'} ▾
      </a>
      <a
        href="#visao"
        className={route === 'overview' ? 'on' : ''}
        aria-current={route === 'overview' ? 'page' : undefined}
        onClick={(e) => navigateTo(e, 'overview')}
      >
        Visão geral
      </a>
      <a
        href="#equipamentos"
        className={equipmentGroupClasses(expanded, Boolean(trail))}
        aria-expanded={expanded}
        onClick={(e) => {
          e.preventDefault();
          if (trail) return trail.back();
          if (!expanded) {
            setClosedAt(undefined);
            if (route !== 'equipment' && route !== 'credentials')
              p.navigate('equipment');
          } else setClosedAt({ request: expandRequest, title: detailTitle });
        }}
      >
        Equipamentos
      </a>
      {expanded && (
        <div className="subm">
          <a
            href="#equipamentos"
            className={
              route === 'equipment' ||
              route === 'adicionar' ||
              route === 'sessao'
                ? 'on'
                : ''
            }
            aria-current={route === 'equipment' ? 'page' : undefined}
            onClick={(e) => navigateTo(e, 'equipment')}
          >
            Lista
          </a>
          <a
            href="#grupos"
            className={route === 'grupos' ? 'on' : ''}
            aria-current={route === 'grupos' ? 'page' : undefined}
            onClick={(e) => navigateTo(e, 'grupos')}
          >
            Grupos
          </a>
          <a
            href="#credenciais"
            className={route === 'credentials' ? 'on' : ''}
            aria-current={route === 'credentials' ? 'page' : undefined}
            onClick={(e) => navigateTo(e, 'credentials')}
          >
            Credenciais
          </a>
        </div>
      )}
      <EventsMenuLink route={route} navigate={(e) => navigateTo(e, 'events')} />
      <PPPMenuLink
        route={route}
        navigate={(e) => navigateTo(e, 'pppoe')}
        open={() => p.navigate('pppoe')}
      />
    </nav>
  );
}
function equipmentGroupClasses(expanded: boolean, current: boolean) {
  if (expanded) return 'grp open';
  return current ? 'grp on' : 'grp';
}

type TopbarProps = {
  p: DesktopProps;
  route: RouteName;
  detailTitle?: string;
  trail?: DetailTrail;
};
export function Topbar({ p, route, detailTitle, trail }: TopbarProps) {
  const [menu, setMenu] = useState('');
  const profileTrigger = useRef<HTMLButtonElement>(null);
  const profileMenu = useRef<HTMLDivElement>(null);
  useEffect(() => {
    if (menu === 'profile')
      profileMenu.current
        ?.querySelector<HTMLElement>('[role=menuitem]')
        ?.focus();
    const doc = profileTrigger.current?.ownerDocument;
    const dismiss = (event: PointerEvent) => {
      if (
        event.target instanceof Node &&
        !profileTrigger.current?.parentElement?.contains(event.target)
      )
        setMenu('');
    };
    doc?.addEventListener('pointerdown', dismiss);
    return () => doc?.removeEventListener('pointerdown', dismiss);
  }, [menu]);
  return (
    <header
      className="top"
      onKeyDown={(e) => {
        if (e.key === 'Escape') {
          setMenu('');
          profileTrigger.current?.focus();
        }
      }}
    >
      <DesktopBreadcrumbs
        p={p}
        route={route}
        detailTitle={detailTitle}
        trail={trail}
      />
      <div className="wrap">
        <Button
          className="ib"
          label="Notificações"
          aria-haspopup="true"
          aria-expanded={menu === 'notifications'}
          onClick={() =>
            setMenu(menu === 'notifications' ? '' : 'notifications')
          }
        >
          <ShellIcon name="bell" />
        </Button>
        {menu === 'notifications' && (
          <div className="dd" role="menu">
            <div className="dh2">Notificações</div>
            <div className="empty">Nenhuma notificação</div>
          </div>
        )}
      </div>
      <Button
        className="ib"
        label="Configurações"
        onClick={() => p.navigate('settings')}
      >
        <ShellIcon name="gear" />
      </Button>
      <DesktopProfileMenu
        p={p}
        menu={menu}
        setMenu={setMenu}
        profileTrigger={profileTrigger}
        profileMenu={profileMenu}
      />
    </header>
  );
}

function SidebarBrand({ connected }: { connected: boolean }) {
  return (
    <>
      <div className="nome">
        <ProductBrand />
      </div>
      <NetworkBadge connected={connected} />
    </>
  );
}

function EventsMenuLink({
  route,
  navigate,
}: {
  route: RouteName;
  navigate: (event: React.MouseEvent) => void;
}) {
  return (
    <a
      href="#eventos"
      className={route === 'events' ? 'on' : ''}
      aria-current={route === 'events' ? 'page' : undefined}
      onClick={navigate}
    >
      Eventos
    </a>
  );
}

function PPPMenuLink({
  route,
  navigate,
  open,
}: {
  route: RouteName;
  navigate: (event: React.MouseEvent) => void;
  open: () => void;
}) {
  const expanded = route === 'pppoe' || route === 'sessao';
  return (
    <>
      <a
        href="#ppp/sessoes"
        className={'grp ' + (expanded ? 'open' : '')}
        aria-expanded={expanded}
        onClick={navigate}
      >
        PPP
      </a>
      {expanded && <PPPMenuLinks navigate={open} />}
    </>
  );
}
