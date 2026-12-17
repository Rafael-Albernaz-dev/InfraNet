import type { ReactNode } from 'react';
import { BlockActions, BlockNote } from './block-header-controls';
import { ErrorBoundary } from './ErrorBoundary';
import type { ScreenReadStatus as ReadStatus } from '../hooks/use-screen-read';
import { ScreenReadSkeleton, ScreenReadStatus } from './ScreenReadStatus';
import { Button } from './Button';

export type DataState =
  | { state: 'unread'; action: () => void; disabled?: boolean }
  | { state: 'loading' }
  | { state: 'refreshing'; content: ReactNode }
  | { state: 'ready'; content: ReactNode }
  | { state: 'empty'; message: string }
  | {
      state: 'failed';
      previous?: ReactNode;
      reason: string;
      technical: string;
      retry: () => void;
      disabled?: boolean;
    }
  | { state: 'not-supported'; resource: string; message?: string }
  | { state: 'unbuilt'; slice: string; label?: string };

function StateContent(p: DataState) {
  switch (p.state) {
    case 'unread':
      return (
        <>
          <p>Ainda sem leitura</p>
          <Button onClick={p.action} disabled={p.disabled}>
            Atualizar
          </Button>
        </>
      );
    case 'loading':
      return (
        <div role="status" aria-label="Carregando">
          <div className="skel" />
          <div className="skel medium" />
          <div className="skel short" />
        </div>
      );
    case 'refreshing':
    case 'ready':
      return null;
    case 'empty':
      return <p>{p.message}</p>;
    case 'failed':
      return (
        <>
          <p role="alert">{p.reason}</p>
          <Button disabled={p.disabled} onClick={p.retry}>
            Tentar novamente
          </Button>
          <details className="det">
            <summary>Detalhe técnico</summary>
            <p>Motivo: {p.technical}</p>
          </details>
        </>
      );
    case 'not-supported':
      return <p>{p.message || `Este modelo não informa ${p.resource}`}</p>;
    case 'unbuilt':
      return (
        <p>
          {p.label && `${p.label} · `}Ainda não existe ({p.slice})
        </p>
      );
  }
}

export function DataBlock({
  title,
  source,
  sourceNote,
  age = '',
  note,
  data,
  actions,
  className,
  rootRef,
  readStatus,
}: {
  title: string;
  source: string;
  sourceNote?: string;
  age?: ReactNode;
  note?: string;
  data: DataState;
  actions?: ReactNode;
  className?: string;
  rootRef?: React.Ref<HTMLDivElement>;
  readStatus?: ReadStatus;
}) {
  if (data.state === 'loading' && readStatus && !readStatus.timedOut)
    return (
      <div ref={rootRef} className={className}>
        <ScreenReadSkeleton title={title} status={readStatus} />
      </div>
    );
  const timedOut = Boolean(readStatus?.timedOut);
  const renderedState = timedOut ? 'failed' : data.state;
  return (
    <ErrorBoundary block={title}>
      <div
        ref={rootRef}
        className={className ? `block ${className}` : 'block'}
        data-state={renderedState}
      >
        <DataBlockHeader
          title={title}
          source={source}
          sourceNote={sourceNote}
          data={data}
          age={age}
          note={note}
          actions={actions}
        />
        <div className="bb">
          {readStatus && (
            <ScreenReadStatus status={readStatus} operation={title} />
          )}
          {!timedOut && <StateContent {...data} />}
          {previousContent(data)}
        </div>
      </div>
    </ErrorBoundary>
  );
}

function previousContent(data: DataState) {
  if (data.state === 'ready' || data.state === 'refreshing')
    return data.content;
  if (data.state === 'failed') return data.previous;
}

function DataBlockHeader({
  title,
  source,
  sourceNote,
  data,
  age,
  note,
  actions,
}: {
  title: string;
  source: string;
  sourceNote?: string;
  data: DataState;
  age: ReactNode;
  note?: string;
  actions?: ReactNode;
}) {
  const showAge = data.state !== 'unread' && data.state !== 'loading' && age;
  return (
    <div className="bh">
      <b>{title}</b>
      {note && <BlockNote note={note} />}
      {data.state === 'refreshing' && (
        <span className="spin" role="status">
          atualizando…
        </span>
      )}
      {actions && <BlockActions>{actions}</BlockActions>}
      <span className="block-source" title={source}>
        {source}
        {sourceNote && (
          <>
            {' '}
            <BlockNote note={sourceNote} />
          </>
        )}
        {typeof showAge === 'string' && showAge ? ` · ${showAge}` : showAge}
      </span>
    </div>
  );
}
