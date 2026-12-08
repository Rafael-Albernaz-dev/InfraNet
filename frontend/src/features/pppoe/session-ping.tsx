import type { PingMeasurement } from '../../platform/wails/console';
import type { SessionIdentity } from '../../shared/session-identity';
import { StoredSessionPing } from './stored-session-ping';
import { useContext } from 'react';
import { ConsoleWorkspaceContext } from '../terminal/console-context';
import type { Device } from '../equipment/equipment-api';
type SessionPingProps = {
  profile: string;
  activation: string;
  device: Device;
  observation: string;
  row: string;
  address: string;
  blocked: boolean;
  offline?: boolean;
  triggerLabel?: string;
  compact?: boolean;
  pingAP?: Device;
  identity?: SessionIdentity;
  beforeOpen?: () => Promise<void>;
  onStart?: () => void;
  afterClose?: () => void;
  onMeasurement?: (sample: PingMeasurement) => void;
};
import { Button } from '../../shared/ui/Button';

export function SessionPing(p: SessionPingProps) {
  const console = useContext(ConsoleWorkspaceContext);
  if (p.offline) return null;
  const open = async () => {
    p.onStart?.();
    await p.beforeOpen?.();
    console?.ping(
      {
        address: p.address,
        via: p.pingAP
          ? `Pelo AP ${p.pingAP.name}`
          : `Pelo concentrador ${p.device.name}`,
        target: {
          device: p.device.id,
          revision: p.device.revision,
          observation: p.observation,
          row: p.row,
          ap: p.pingAP?.id,
          session: p.identity,
        },
      },
      p.afterClose,
      p.onMeasurement,
    );
  };
  return <PingTrigger p={p} open={open} />;
}

function PingTrigger({
  p,
  open,
}: {
  p: SessionPingProps;
  open: () => Promise<void>;
}) {
  const details = !p.pingAP && !p.compact;
  return (
    <>
      {details && (
        <p>
          Abre uma janela de terminal; o ping roda no {p.device.name} até você
          fechar.
        </p>
      )}
      <div className={p.compact ? undefined : 'actions'}>
        <Button
          kind={!p.compact || p.triggerLabel ? 'primary' : undefined}
          disabled={p.blocked || !p.device.active || !p.device.fingerprint}
          onClick={open}
        >
          {p.triggerLabel || 'Ping'}
        </Button>
        {!p.pingAP && <StoredSessionPing {...p} onlyWhenStored={p.compact} />}
      </div>
      {details && (
        <p className="muted">Não responder não significa estar offline.</p>
      )}
    </>
  );
}
