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
          {selected.client ? ` · ${selected.client}` : ''}
        </h1>
        <div className="meta">
          Sessão PPPoE · {device.name} · {selected.state || 'ONLINE'} · IP{' '}
          {selected.address || 'Não informado nesta leitura'}
          {selected.context?.profile && ` · ${selected.context.profile}`}
          {selected.state !== 'OFFLINE' &&
            ` · conectado há ${formatPPUptime(selected.uptime)}`}
          {selected.state === 'OFFLINE' ? (
            ` · desconectou em ${formatDate(selected.absent_end || '')}`
          ) : (
            <span className="st-on">
              {' '}
              · Ao vivo ↓ {formatInstantRate(p.sample?.download)} ↑{' '}
              {formatInstantRate(p.sample?.upload)}
            </span>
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
