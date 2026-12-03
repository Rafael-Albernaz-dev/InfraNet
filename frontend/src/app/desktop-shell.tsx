import { ConsoleWorkspaceContext } from '../features/terminal/console-context';
import { PPPMenuLinks } from '../features/pppoe/ppp-menu-links';
import { NetworkBadge } from '../features/equipment/network-pulse';
import {
  collectorClock,
  useCollector,
} from '../features/access/collector/collector-context';
import { useContext, useEffect, useRef, useState } from 'react';
import {
  NavigationControlsContext,
  type EventsSubPage,
} from './navigation-controls';
import {
  useWorkspace,
  type NavContextTarget,
} from '../shared/workspace-context';
import type { DesktopProps, RouteName } from '../features/access/desktop-model';
import { DesktopProfileMenu } from './desktop-profile-menu';
import { Button } from '../shared/ui/Button';
import {
  contextMenuPoint,
  isContextMenuKey,
} from '../shared/ui/context-menu-utils';
import { ProductBrand } from '../shared/ui/ProductBrand';
import type { DetailTrail } from '../shared/ui/DetailTitle';
import { ShellIcon } from '../shared/ui/ShellIcon';

function navItemHandlers(
  ws: ReturnType<typeof useWorkspace>,
  target: NavContextTarget,
  onOpen: () => void,
) {
  return {
    onClick: (e: React.MouseEvent) => {
      e.preventDefault();
      if (e.ctrlKey || e.metaKey) {
        ws?.openInNewTab(target.route, target.label, e.shiftKey);
        return;
      }
      onOpen();
    },
    onAuxClick: (e: React.MouseEvent) => {
      if (e.button !== 1) return;
      e.preventDefault();
      ws?.openInNewTab(target.route, target.label, e.shiftKey);
    },
    onContextMenu: (e: React.MouseEvent) => {
      if (!ws?.openNavContextMenu) return;
      e.preventDefault();
      ws.openNavContextMenu(target, e.clientX, e.clientY);
    },
    onKeyDown: (e: React.KeyboardEvent<HTMLElement>) => {
      if (!ws?.openNavContextMenu || !isContextMenuKey(e)) return;
      e.preventDefault();
      const pt = contextMenuPoint(e.currentTarget);
      ws.openNavContextMenu(target, pt.x, pt.y);
    },
  };
}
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
    ['equipment', 'credentials', 'grupos', 'lixeira', 'adicionar'].includes(
      route,
    ) &&
    (!closedAt ||
      closedAt.request !== expandRequest ||
      closedAt.title !== detailTitle);
  const ws = useWorkspace();
  const navigateTo = (next: RouteName) => p.navigate(next);
  const company = p.companies.find((c) => c.id === p.activeProfile);
  return (
    <nav className="side" aria-label="Menu">
      <SidebarBrand connected={p.connected} />
      <a
        href="#empresas"
        className="emp"
        {...navItemHandlers(
          ws,
          { title: 'Selecionar empresa', route: 'empresas', label: 'Empresas' },
          () => navigateTo('companies'),
        )}
      >
        {company?.name || 'Selecionar empresa'} ▾
      </a>
      <a
        href="#visao"
        className={route === 'overview' ? 'on' : ''}
        aria-current={route === 'overview' ? 'page' : undefined}
        {...navItemHandlers(
          ws,
          { title: 'Visão geral', route: 'visao', label: 'Visão geral' },
          () => navigateTo('overview'),
        )}
      >
        Visão geral
      </a>
      <a
        href="#equipamentos"
        className={equipmentGroupClasses(expanded, Boolean(trail))}
        aria-expanded={expanded}
        {...navItemHandlers(
          ws,
          {
            title: 'Equipamentos',
            route: 'equipamentos',
            label: 'Equipamentos',
          },
          () => {
            if (trail) return trail.back();
            if (!expanded) {
              setClosedAt(undefined);
              if (route !== 'equipment' && route !== 'credentials')
                p.navigate('equipment');
            } else setClosedAt({ request: expandRequest, title: detailTitle });
          },
        )}
      >
        Equipamentos
      </a>
      {expanded && <EquipmentSubMenu route={route} navigateTo={navigateTo} />}
      <EventsMenuLink route={route} open={() => p.navigate('events')} />
      <PPPMenuLink route={route} open={() => p.navigate('pppoe')} />
      <a
        href="#ia"
        className={route === 'ai' ? 'on' : ''}
        aria-current={route === 'ai' ? 'page' : undefined}
        {...navItemHandlers(
          ws,
          {
            title: 'Perguntar à IA',
            route: 'ia',
            label: 'Perguntar à IA',
          },
          () => navigateTo('ai'),
        )}
      >
        Perguntar à IA
      </a>
    </nav>
  );
}
function EquipmentSubMenu({
  route,
  navigateTo,
}: {
  route: RouteName;
  navigateTo: (next: RouteName) => void;
}) {
  const ws = useWorkspace();
  const listOn =
    route === 'equipment' || route === 'adicionar' || route === 'sessao';
  return (
    <div className="subm">
      <a
        href="#equipamentos"
        className={listOn ? 'on' : ''}
        aria-current={route === 'equipment' ? 'page' : undefined}
        {...navItemHandlers(
          ws,
          {
            title: 'Equipamentos · Lista',
            route: 'equipamentos',
            label: 'Equipamentos',
          },
          () => navigateTo('equipment'),
        )}
      >
        Lista
      </a>
      <a
        href="#grupos"
        className={route === 'grupos' ? 'on' : ''}
        aria-current={route === 'grupos' ? 'page' : undefined}
        {...navItemHandlers(
          ws,
          { title: 'Grupos', route: 'grupos', label: 'Grupos' },
          () => navigateTo('grupos'),
        )}
      >
        Grupos
      </a>
      <a
        href="#credenciais"
        className={route === 'credentials' ? 'on' : ''}
        aria-current={route === 'credentials' ? 'page' : undefined}
        {...navItemHandlers(
          ws,
          {
            title: 'Credenciais',
            route: 'credenciais',
            label: 'Credenciais',
          },
          () => navigateTo('credentials'),
        )}
      >
        Credenciais
      </a>
      <TrashMenuLink route={route} navigateTo={navigateTo} />
    </div>
  );
}

function TrashMenuLink({
  route,
  navigateTo,
}: {
  route: RouteName;
  navigateTo: (next: RouteName) => void;
}) {
  const ws = useWorkspace();
  const count = ws?.trashedCount ?? 0;
  return (
    <a
      href="#lixeira"
      className={route === 'lixeira' ? 'on' : ''}
      aria-current={route === 'lixeira' ? 'page' : undefined}
      {...navItemHandlers(
        ws,
        { title: 'Lixeira', route: 'lixeira', label: 'Lixeira' },
        () => navigateTo('lixeira'),
      )}
    >
      Lixeira
      {count > 0 && <span className="subm-count">{count}</span>}
    </a>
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
function TerminalTrigger({ disabled }: { disabled: boolean }) {
  const terminal = useContext(ConsoleWorkspaceContext);
  if (!terminal) return null;
  return (
    <Button
      className="console-trigger"
      onClick={terminal.pick}
      disabled={disabled}
      aria-haspopup="dialog"
    >
      <ShellIcon name="terminal" /> Terminal
    </Button>
  );
}

export function Topbar({
  p,
  secondaryOnly,
}: TopbarProps & { secondaryOnly?: boolean }) {
  const nav = useContext(NavigationControlsContext);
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
      <nav className="nav12" aria-label="Navegação">
        <Button
          disabled={!nav?.canBack}
          title="Voltar (Alt+←, botão lateral do mouse)"
          aria-label="Voltar"
          onClick={() => nav?.back()}
        >
          ←
        </Button>
        <Button
          disabled={!nav?.canForward}
          title="Avançar (Alt+→)"
          aria-label="Avançar"
          onClick={() => nav?.forward()}
        >
          →
        </Button>
      </nav>
      {!secondaryOnly && (
        <>
          <TerminalTrigger disabled={!p.connected || p.busy} />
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
        </>
      )}
    </header>
  );
}

function SidebarBrand({ connected }: { connected: boolean }) {
  const { status } = useCollector();
  return (
    <>
      <div className="nome">
        <ProductBrand />
      </div>
      {status.selected && !status.connected ? (
        <span
          className="selo-rede sem"
          role="status"
          aria-live="polite"
          title={`Servidor ${status.host} sem resposta`}
        >
          Coletor sem resposta
          <small>
            Dados até {collectorClock(status.last_response)} · servidor{' '}
            {status.host} sem resposta.
          </small>
        </span>
      ) : (
        <NetworkBadge connected={connected} />
      )}
    </>
  );
}

const EVENTS_SUB_ITEMS: readonly [EventsSubPage, string, string, string][] = [
  ['general', '#eventos', 'eventos', 'Eventos gerais'],
  ['drops', '#eventos/quedas', 'eventos/quedas', 'Quedas PPP'],
  ['logs', '#eventos/logs', 'eventos/logs', 'Logs'],
];

function EventsMenuLink({
  route,
  open,
}: {
  route: RouteName;
  open: () => void;
}) {
  const ws = useWorkspace();
  const nav = useContext(NavigationControlsContext);
  const expanded = route === 'events';
  const current = nav?.eventsSub || 'general';
  return (
    <>
      <a
        href="#eventos"
        className={'grp ' + (expanded ? 'open' : '')}
        aria-expanded={expanded}
        {...navItemHandlers(
          ws,
          { title: 'Eventos', route: 'eventos', label: 'Eventos' },
          () => {
            nav?.setEventsSub('general');
            open();
          },
        )}
      >
        Eventos
      </a>
      {expanded && (
        <div className="subm">
          {EVENTS_SUB_ITEMS.map(([sub, href, wsRoute, label]) => (
            <a
              key={sub}
              href={href}
              className={current === sub ? 'on' : ''}
              aria-current={current === sub ? 'page' : undefined}
              {...navItemHandlers(
                ws,
                {
                  title: `Eventos · ${label}`,
                  route: wsRoute,
                  label: `Eventos · ${label}`,
                },
                () => {
                  nav?.setEventsSub(sub);
                  open();
                },
              )}
            >
              {label}
            </a>
          ))}
        </div>
      )}
    </>
  );
}

function PPPMenuLink({ route, open }: { route: RouteName; open: () => void }) {
  const ws = useWorkspace();
  const expanded = route === 'pppoe' || route === 'sessao';
  return (
    <>
      <a
        href="#ppp/sessoes"
        className={'grp ' + (expanded ? 'open' : '')}
        aria-expanded={expanded}
        {...navItemHandlers(
          ws,
          {
            title: 'PPP',
            route: 'ppp/sessoes',
            label: 'PPP · Sessões PPPoE',
          },
          open,
        )}
      >
        PPP
      </a>
      {expanded && <PPPMenuLinks navigate={open} />}
    </>
  );
}
