import { readingAge } from '../equipment/equipment-reading-format';
import { Button } from '../../shared/ui/Button';
import type { PPPEntry } from '../../platform/wails/ppp-catalog';

export function PPPSecretsHeader({
  counts,
  totalFallback,
  showRemoved,
  onToggleRemoved,
}: {
  counts?: Record<string, number>;
  totalFallback: number;
  showRemoved: boolean;
  onToggleRemoved: () => void;
}) {
  const total = counts?.TOTAL ?? totalFallback;
  const blocked = counts?.BLOCKED ?? 0;
  const disabled = counts?.DISABLED ?? 0;
  const removed = counts?.REMOVED ?? (showRemoved ? totalFallback : 0);
  if (showRemoved) {
    return (
      <>
        <div className="bar">
          <b>{removed} removidos no último ano</b>
          <span className="grow" />
          <Button onClick={onToggleRemoved}>Voltar aos cadastros</Button>
        </div>
        <p className="muted">
          A senha nunca é lida. O nome do cliente vem do comentário e fica só
          neste computador.
        </p>
        <p className="muted">
          Removido: o cadastro saiu do roteador; o ERP tira assim o cliente
          cancelado. Ele não conta nos totais e fica nesta lista por 1 ano.
          &quot;Notado em&quot; é a primeira leitura sem o cadastro.
        </p>
      </>
    );
  }
  return (
    <>
      <div className="bar">
        <b>
          {total} cadastros
          {blocked > 0 ? ` · ${blocked} bloqueados` : ''}
        </b>
        <span className="grow" />
        {removed > 0 && (
          <Button onClick={onToggleRemoved}>Ver removidos ({removed})</Button>
        )}
      </div>
      {disabled > 0 && (
        <p role="note">
          <b>
            {disabled} de {total} cadastros estão desativados no roteador: quem
            autentica é o RADIUS.
          </b>{' '}
          Eles aparecem em itálico, como no WebFig.
        </p>
      )}
      <p className="muted">
        A senha nunca é lida. O nome do cliente vem do comentário e fica só
        neste computador.
      </p>
    </>
  );
}

export function SessionStateBadge({
  state,
  absentEnd,
  blocked,
}: {
  state?: string;
  absentEnd?: string;
  blocked?: boolean;
}) {
  if (state === 'OFFLINE') {
    const age = readingAge(absentEnd);
    return (
      <>
        <span className="st-off">OFFLINE</span>
        {age && (
          <>
            {' '}
            <small className="muted">{age}</small>
          </>
        )}
        {blocked && <span className="tag">Bloqueado</span>}
      </>
    );
  }
  return (
    <>
      <span className="st-on">{state || 'ONLINE'}</span>
      {blocked && <span className="tag">Bloqueado</span>}
    </>
  );
}

export function PPPStateCell({
  entry,
  value,
}: {
  entry: PPPEntry;
  value: string | number;
}) {
  if (entry.kind === 'removed' || entry.state === 'REMOVED') return '—';
  const blocked = entry.blocked ?? entry.session?.blocked;
  if (
    entry.state === 'OFFLINE' ||
    entry.state === 'ONLINE' ||
    value === 'ONLINE'
  ) {
    return (
      <SessionStateBadge
        state={entry.state || String(value)}
        absentEnd={entry.session?.absent_end}
        blocked={blocked}
      />
    );
  }
  if (entry.kind === 'secret' && !entry.state) {
    return (
      <>
        Sem sessão vista
        {blocked && <span className="tag">Bloqueado</span>}
      </>
    );
  }
  return <span className={stateToneClass(value)}>{value}</span>;
}

function stateToneClass(value: string | number) {
  if (value === 'OFFLINE' || value === 'Inválido') return 'st-off';
  if (value === 'ONLINE' || value === 'Válido') return 'st-on';
  return undefined;
}
