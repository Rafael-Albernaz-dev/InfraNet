import { formatDate } from '../equipment/network-format';
import { formatInstantRate } from './live-rate-cache';
import type { PPReadRow } from '../../platform/wails/presentation';
import { formatPPUptime } from '../equipment/pppoe-format';
import type { PPPoESessionDetailProps } from './pppoe-session-props';
import { Button } from '../../shared/ui/Button';
export function SessionHeader(
  p: PPPoESessionDetailProps & { sample?: PPReadRow },
) {
  const { selected, device, detailIntentRef, select, detailHeadingRef } = p;
  return (
    <div className="head">
      <div className="grow">
        <h1 tabIndex={-1} ref={detailHeadingRef}>
          {selected.login}
          {selected.client && (
            <span className="detail-client-name"> · {selected.client}</span>
          )}
        </h1>
        <div className="meta">
          Sessão PPPoE · {device.name} ·{' '}
          <span className={selected.state === 'OFFLINE' ? undefined : 'st-on'}>
            {selected.state || 'ONLINE'}
          </span>{' '}
          · IP {selected.address || 'Não informado nesta leitura'}
          {selected.context?.profile && ` · ${selected.context.profile}`}
          {selected.state !== 'OFFLINE' &&
            ` · conectado há ${formatSessionUptime(selected.uptime)}`}
          {selected.state === 'OFFLINE' ? (
            ` · desconectou em ${formatDate(selected.absent_end || '')}`
          ) : (
            <SessionLiveBadge sample={p.sample} />
          )}
        </div>
      </div>
      <Button
        onClick={() => {
          ++detailIntentRef.current;
          select(undefined);
          p.back();
        }}
      >
        Voltar
      </Button>
    </div>
  );
}

function formatSessionUptime(
  value: PPPoESessionDetailProps['selected']['uptime'],
) {
  const label = formatPPUptime(value);
  return /^\d+ d$/.test(label) ? label + ' 0 h' : label;
}

function SessionLiveBadge({ sample }: { sample?: PPReadRow }) {
  return (
    <span
      className="session-live-badge"
      role="group"
      aria-label="Tráfego ao vivo da sessão"
    >
      <span className="session-live-label">
        <i className={sample ? 'session-live-active' : undefined} />
        Ao vivo
      </span>
      ↓ <b>{formatInstantRate(sample?.download)}</b>↑{' '}
      <b>{formatInstantRate(sample?.upload)}</b>
    </span>
  );
}
