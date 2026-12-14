import { overviewShortcuts, type OverviewShortcut } from '../overview-shortcut';
import { useWorkspace } from '../workspace-context';
import { Button } from './Button';

export function OverviewFilter({ shortcut }: { shortcut: OverviewShortcut }) {
  const workspace = useWorkspace();
  const [route, title] = overviewShortcuts[shortcut];
  return (
    <div className="bar">
      <span>Filtro da Visão geral · {title}</span>
      <Button onClick={() => workspace?.openRoute?.(route)}>
        Limpar filtro
      </Button>
    </div>
  );
}
