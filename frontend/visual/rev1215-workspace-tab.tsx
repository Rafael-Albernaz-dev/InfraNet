import { WorkspaceTabBar } from '../src/app/workspace-tabs';
const noop = () => {};

export function rev1215WorkspaceTab(
  scene: string,
  route: string,
  device: string,
) {
  if (scene.startsWith('r1216-')) scene = 'r1215-18-sessao-resumo';
  if (!scene.startsWith('r1215-')) return undefined;
  const fixtureTitle = scene.match(/r1215-(\d{2})-/)?.[1];
  const workspaceLabel =
    {
      '01': 'Visão geral',
      '02': 'Equipamentos',
      '03': 'Grupos',
      '05': 'Configurações',
      '06': 'Configurações',
      '07': 'PPP · Sessões PPPoE',
      '18': 'cliente-0001',
      '19': 'cliente-0001',
      '20': 'cliente-0001',
      '21': 'cliente-0001',
      '22': 'cliente-0001',
    }[fixtureTitle || ''] || device;

  if (!workspaceLabel) return undefined;
  return (
    <WorkspaceTabBar
      tabs={[{ id: 'fixture-tab', route, label: workspaceLabel }]}
      activeIndex={0}
      closedCount={0}
      onSelect={noop}
      onClose={noop}
      onCloseOthers={noop}
      onReopenClosed={noop}
      onMoveToWindow={noop}
    />
  );
}
