import { useContext } from 'react';
import type { DesktopProps, RouteName } from '../features/access/desktop-model';
import { SessionRoute } from '../features/equipment/session-navigation';
import type { DetailTrail } from '../shared/ui/DetailTitle';

type BreadcrumbProps = {
  p: DesktopProps;
  route: RouteName;
  detailTitle?: string;
  trail?: DetailTrail;
};
export function DesktopBreadcrumbs({
  p,
  route,
  detailTitle,
  trail,
}: BreadcrumbProps) {
  const session = useContext(SessionRoute);
  return (
    <nav className="bc" aria-label="Caminho">
      {(route === 'credentials' ||
        route === 'grupos' ||
        route === 'adicionar' ||
        route === 'sessao' ||
        (route === 'equipment' && detailTitle)) && (
        <>
          <a
            href="#equipamentos"
            onClick={(e) => {
              e.preventDefault();
              p.navigate(route === 'sessao' ? 'pppoe' : 'equipment');
            }}
          >
            {route === 'sessao' ? 'PPP' : 'Equipamentos'}
          </a>
          <span aria-hidden="true">›</span>
        </>
      )}
      {route === 'sessao' && detailTitle && (
        <>
          <a
            href="#equipamentos"
            onClick={(event) => {
              event.preventDefault();
              session?.back();
            }}
          >
            {detailTitle}
          </a>
          <span aria-hidden="true">›</span>
        </>
      )}
      {route === 'equipment' && trail && (
        <>
          <a
            href="#equipamentos"
            onClick={(event) => {
              event.preventDefault();
              trail.back();
            }}
          >
            {trail.parent}
          </a>
          <span aria-hidden="true">›</span>
        </>
      )}
      <b aria-current="page">
        {currentLabel(route, detailTitle, session?.target?.login)}
      </b>
    </nav>
  );
}
function currentLabel(
  route: RouteName,
  detailTitle: string | undefined,
  login: string | undefined,
) {
  if (route === 'sessao') return login;
  if (route === 'equipment' && detailTitle) return detailTitle;
  return (
    (
      {
        pppoe: 'PPP',
        events: 'Eventos',
        vitrine: 'Vitrine',
        overview: 'Visão geral',
        settings: 'Configurações',
        credentials: 'Credenciais',
        grupos: 'Grupos',
        adicionar: 'Adicionar equipamento',
      } as Partial<Record<RouteName, string>>
    )[route] || 'Equipamentos'
  );
}
