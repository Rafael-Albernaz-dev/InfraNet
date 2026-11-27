import { Button } from '../../shared/ui/Button';
import { useDisplayNow } from '../equipment/equipment-snapshot';
import { formatDuration } from '../equipment/network-format';
import { equipmentType } from '../equipment/equipment-layout';
import { equipmentMessage, type Device } from '../equipment/equipment-api';
import { useTerminalSession } from './use-terminal-session';
import { RadioCodes } from '../equipment/radio-contract';

type Props = {
  scope: { profile: string; activation: string };
  device: Device;
  alternate?: string;
  close: () => void;
  openDevice: () => void;
};

export function TerminalScreen({
  scope,
  device,
  alternate,
  close,
  openDevice,
}: Props) {
  const { mount, ...term } = useTerminalSession(scope, device.id, alternate);
  const now = useDisplayNow(1000);
  const name = term.info?.name ?? device.name;
  const label = `Terminal · ${name}`;
  const address = term.info?.address ?? device.address;
  return (
    <section
      className="console-screen"
      data-route="terminal"
      aria-label={label}
    >
      <TerminalHeader
        {...{ label, device, address, now, close, openDevice }}
        status={{
          info: term.info,
          openedAt: term.openedAt,
          connected: term.connected,
        }}
        alternate={term.useOther}
      />
      <div className="console-notice">
        <div>
          Você está no{' '}
          <b>
            {name} ({address})
          </b>
          . Os comandos vão direto para o equipamento, como no WinBox.
        </div>
        <div className="muted">
          O app guarda quando o terminal abriu e fechou e as linhas
          reconhecidas, com senha mascarada. A saída fica só na tela.
        </div>
      </div>
      {term.closed && !term.signIn && (
        <div className="console-notice console-lost" role="alert">
          {term.closed === RadioCodes.SSH_CONNECTION_LOST
            ? lostConnection(name, term.closedAt)
            : closeReason(term.closed)}
          <Button onClick={term.reconnect}>Reconectar</Button>
        </div>
      )}
      {term.idle && (
        <div className="console-notice" role="status">
          O terminal fecha em 1 min por inatividade.{' '}
          <Button onClick={term.keepOpen}>Continuar</Button>
        </div>
      )}
      <div className="console-body">
        <div className="console-emulator" ref={mount} />
        {term.signIn && (
          <TerminalSignIn
            user={term.signIn.user}
            login={term.submit}
            cancel={term.cancelSignIn}
          />
        )}
      </div>
    </section>
  );
}

type HeaderProps = {
  label: string;
  device: Device;
  address: string;
  now: number;
  close: () => void;
  openDevice: () => void;
  alternate: () => void;
  status: Pick<
    ReturnType<typeof useTerminalSession>,
    'info' | 'openedAt' | 'connected'
  >;
};

function TerminalHeader({
  label,
  device,
  address,
  now,
  close,
  openDevice,
  alternate,
  status,
}: HeaderProps) {
  return (
    <header className="console-header">
      <div>
        <h1>
          {label} <span className="muted">{address}</span>
        </h1>
        <div>
          {equipmentType(device.role)} · SSH porta{' '}
          {status.info?.port ?? device.port}
          {status.info && (
            <>
              {' '}
              · usuário <b>{status.info.user}</b> ·{' '}
              {status.info.credential
                ? `credencial ${status.info.credential}`
                : 'digitado agora, senha não guardada'}
            </>
          )}
          {status.openedAt > 0 && status.connected && (
            <>
              {' '}
              · <b className="console-connected">conectado</b> há{' '}
              {formatDuration((now - Math.min(now, status.openedAt)) / 1000)}
            </>
          )}
          {status.info?.version && ` · ${status.info.version}`}
        </div>
      </div>
      <div className="actions">
        <Button onClick={openDevice}>Abrir a ficha</Button>
        <Button onClick={alternate}>Entrar com outro usuário</Button>
        <Button onClick={close}>Fechar terminal</Button>
      </div>
    </header>
  );
}

function closeReason(code: string) {
  if (code === 'LIMIT_EXCEEDED')
    return 'Já há 4 terminais abertos. Feche um para continuar.';
  if (code === 'TERMINAL_IDLE') return 'Terminal fechado por inatividade.';
  return equipmentMessage(code);
}

function TerminalSignIn(p: {
  user: string;
  login: (user: string, password: string) => void;
  cancel: () => void;
}) {
  return (
    <form
      className="console-sign-in"
      autoComplete="off"
      onSubmit={(event) => {
        event.preventDefault();
        const form = event.currentTarget;
        const data = new FormData(form);
        form.reset();
        p.login(
          String(data.get('user') ?? ''),
          String(data.get('password') ?? ''),
        );
      }}
    >
      <label>
        Usuário{' '}
        <input
          autoComplete="off"
          name="user"
          required
          maxLength={128}
          defaultValue={p.user}
        />
      </label>
      <label>
        Senha{' '}
        <input
          autoComplete="off"
          name="password"
          type="password"
          required
          maxLength={256}
        />
      </label>
      <div className="actions">
        <Button onClick={p.cancel}>Cancelar</Button>
        <Button type="submit" kind="primary">
          Conectar
        </Button>
      </div>
    </form>
  );
}

function lostConnection(name: string, at: number) {
  const time = new Date(at).toLocaleTimeString([], {
    hour: '2-digit',
    minute: '2-digit',
  });
  return `Conexão perdida com ${name} às ${time}. Nada foi apagado`;
}
