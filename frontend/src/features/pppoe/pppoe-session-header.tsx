import { useState } from 'react';
import { useDisplayNow } from '../equipment/equipment-snapshot';
import { formatDate, formatRate } from '../equipment/network-format';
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
          {selected.blocked && (
            <>
              · <span className="st-aviso">Bloqueado</span>{' '}
            </>
          )}
          · IP {selected.address || 'Não informado nesta leitura'}
          {selected.context?.profile && ` · ${selected.context.profile}`}
          {selected.state !== 'OFFLINE' && (
            <SessionClock
              key={JSON.stringify([
                p.current.observation_id,
                selected.row_id,
                selected.uptime?.min,
              ])}
              uptime={selected.uptime}
            />
          )}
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

function SessionClock({
  uptime,
}: {
  uptime: PPPoESessionDetailProps['selected']['uptime'];
}) {
  const [received] = useState(Date.now);
  const now = useDisplayNow(uptime?.known ? 1000 : 0);
  const delta = Math.max(0, Math.floor((now - received) / 1000)) * 1e9;
  const current = uptime?.known
    ? { ...uptime, min: uptime.min + delta, max: uptime.max + delta }
    : uptime;
  return ' · conectado há ' + formatPPUptime(current, 'header');
}

function SessionLiveBadge({ sample }: { sample?: PPReadRow }) {
  const point = sample?.traffic?.points.at(-1);
  const instant = (side: 'd' | 'u') =>
    point
      ? formatRate(point.gap ? undefined : point[side])
      : formatInstantRate(side === 'd' ? sample?.download : sample?.upload);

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
      ↓ <b>{instant('d')}</b>↑ <b>{instant('u')}</b>
    </span>
  );
}
