export function WorkspaceTitle({ title }: { title: string }) {
  return (
    <div className="workspace-title" aria-label="Aba aberta">
      <span aria-current="page">{title}</span>
    </div>
  );
}
