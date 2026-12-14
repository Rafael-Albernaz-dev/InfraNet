import { Children, Fragment, isValidElement } from 'react';
import type { ReactNode } from 'react';
import { Button } from './Button';
import { Popover } from './Popover';

function actionItems(children: ReactNode): ReactNode[] {
  return Children.toArray(children).flatMap((item) =>
    isValidElement<{ children?: ReactNode }>(item) && item.type === Fragment
      ? actionItems(item.props.children)
      : [item],
  );
}

export function BlockActions({ children }: { children: ReactNode }) {
  const items = actionItems(children);
  return (
    <div
      className="block-actions"
      data-multiple={items.length > 1 || undefined}
    >
      <div className="block-actions-inline">{children}</div>
      {items.length > 1 && (
        <Popover
          label="Ações"
          triggerLabel="Ações ▾"
          menuClassName="block-actions-menu"
        >
          {children}
        </Popover>
      )}
    </div>
  );
}

export function BlockNote({ note }: { note: string }) {
  return (
    <Button
      className="block-note"
      title={note}
      data-note={note}
      aria-label={`Sobre este bloco: ${note}`}
    >
      ⓘ
    </Button>
  );
}
