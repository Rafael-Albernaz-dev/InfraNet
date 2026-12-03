import { useContext } from 'react';
import {
  contextMenuPoint,
  isContextMenuKey,
} from '../../shared/ui/context-menu-utils';
import { useWorkspace } from '../../shared/workspace-context';
import { PPPMenuNavigation } from './ppp-menu-navigation';
import { PPP_SCREENS } from './ppp-columns';

const PPP_ROUTE_SLUGS: Record<string, string> = {
  sessions: 'ppp/sessoes',
  servers: 'ppp/servidores',
  secrets: 'ppp/cadastros',
  profiles: 'ppp/planos',
  l2tp: 'ppp/l2tp',
};

export function PPPMenuLinks({ navigate }: { navigate: () => void }) {
  const ws = useWorkspace();
  const menu = useContext(PPPMenuNavigation);
  const screens = PPP_SCREENS.filter(([screen]) => screen !== 'history');
  return (
    <div className="subm">
      {screens.map(([screen, label]) => {
        const target = {
          title: `PPP · ${label}`,
          route: PPP_ROUTE_SLUGS[screen] || `ppp/${screen}`,
          label: `PPP · ${label}`,
        };
        return (
          <a
            key={screen}
            href={'#ppp/' + screen}
            className={menu?.screen === screen ? 'on' : ''}
            aria-current={menu?.screen === screen ? 'page' : undefined}
            onClick={(e) => {
              e.preventDefault();
              if (e.ctrlKey || e.metaKey) {
                ws?.openInNewTab(target.route, target.label, e.shiftKey);
                return;
              }
              menu?.setScreen(screen);
              navigate();
            }}
            onAuxClick={(e) => {
              if (e.button !== 1) return;
              e.preventDefault();
              ws?.openInNewTab(target.route, target.label, e.shiftKey);
            }}
            onContextMenu={(e) => {
              if (!ws?.openNavContextMenu) return;
              e.preventDefault();
              ws.openNavContextMenu(target, e.clientX, e.clientY);
            }}
            onKeyDown={(e) => {
              if (!ws?.openNavContextMenu || !isContextMenuKey(e)) return;
              e.preventDefault();
              const pt = contextMenuPoint(e.currentTarget);
              ws.openNavContextMenu(target, pt.x, pt.y);
            }}
          >
            {label}
          </a>
        );
      })}
    </div>
  );
}
