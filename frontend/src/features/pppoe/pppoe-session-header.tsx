import { formatDate } from '../equipment/network-format';
import { formatInstantRate } from './live-rate-cache';
import type { PPReadRow } from '../../platform/wails/presentation';
import { formatPPUptime } from '../equipment/pppoe-format';
import type { PPPoESessionDetailProps } from './pppoe-session-props';
export function SessionHeader(
  p: PPPoESessionDetailProps & { sample?: PPReadRow; embedded?: boolean },
) {
  const { selected, device, detailHeadingRef, embedded } = p;
  const Heading = embedded ? 'h2' : 'h1';
  return (
    <div className="head">
      <div className="grow">
        <Heading tabIndex={-1} ref={detailHeadingRef}>
          {selected.login}
          {selected.client && (
            <span className="detail-client-name"> · {selected.client}</span>
          )}
        </Heading>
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
