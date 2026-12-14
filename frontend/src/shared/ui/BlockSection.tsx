import type { ReactNode, Ref } from 'react';
import { BlockNote } from './block-header-controls';

export function BlockSection({
  title,
  className,
  id,
  note,
  rootRef,
  children,
}: {
  title: string;
  className: string;
  id?: string;
  note?: string;
  rootRef?: Ref<HTMLElement>;
  children: ReactNode;
}) {
  return (
    <section
      ref={rootRef}
      id={id}
      aria-label={title}
      className={`block ${className}`}
    >
      <div className="bh">
        <h2>{title}</h2>
        {note && <BlockNote note={note} />}
      </div>
      <div className="bb">{children}</div>
    </section>
  );
}
