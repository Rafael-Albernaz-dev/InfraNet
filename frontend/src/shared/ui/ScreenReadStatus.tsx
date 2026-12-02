import type { ScreenReadStatus as Status } from '../read-deadline';
import { Button } from './Button';

export function ScreenReadStatus({
  status,
  operation,
}: {
  status: Status;
  operation: string;
}) {
  if (status.timedOut) {
    return (
      <>
        <p role="alert">
          <strong className="st-off">Não carregou em 15 s.</strong> O coletor
          não respondeu a tempo. As outras telas continuam funcionando.
        </p>
        <Button kind="primary" onClick={status.retry}>
          Tentar de novo
        </Button>
        <details className="det">
          <summary>Detalhe técnico</summary>
          <p>{operation} · pista de leitura · sem resposta em 15 s</p>
        </details>
      </>
    );
  }
  if (status.elapsed < 3) return null;
  return (
    <div className="note screen-read-message" role="status">
      <span className="spin">Ainda carregando · {status.elapsed} s</span>
      <span>
        O coletor está demorando para responder. Você pode trocar de tela; esta
        continua carregando.
      </span>
      <Button onClick={status.retry}>Tentar de novo</Button>
    </div>
  );
}

export function ScreenReadSkeleton({
  title,
  status,
}: {
  title: string;
  status: Status;
}) {
  return (
    <>
      {status.elapsed >= 3 ? (
        <ScreenReadStatus status={status} operation={title} />
      ) : (
        <p
          className="muted screen-read-message"
          role="status"
          aria-label="Carregando"
        >
          <span className="spin">
            Carregando{' '}
            {title === title.toUpperCase()
              ? title
              : title.toLocaleLowerCase('pt-BR')}
            …
          </span>
        </p>
      )}
      <div className="screen-read-skeleton" aria-busy="true" aria-hidden="true">
        {Array.from({ length: 8 }, (_, row) => (
          <div key={row}>
            {Array.from({ length: 5 }, (_, column) => (
              <div className="skel" key={column} />
            ))}
          </div>
        ))}
      </div>
    </>
  );
}
