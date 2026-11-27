import { useWorkspace } from '../workspace-context';

export function WorkspaceTitle({ title }: { title: string }) {
  const ws = useWorkspace();
  if (ws) return null;
  return (
    <div className="workspace-title" aria-label="Aba aberta">
      <span aria-current="page">{title}</span>
    </div>
  );
}
