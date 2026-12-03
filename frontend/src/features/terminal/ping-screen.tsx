import { useEffect, useRef, useState } from 'react';
import { Button } from '../../shared/ui/Button';
import { consoleAPI, type PingTarget } from '../../platform/wails/console';
import { createEmulator, fromBase64 } from './console-emulator';

export type PingScreenTarget = {
  target: PingTarget;
  address: string;
  via?: string;
};
type Props = {
  scope: { profile: string; activation: string };
  ping: PingScreenTarget;
  close: () => void;
};

export function PingScreen({ scope, ping, close }: Props) {
  const { mount, error, active, stop, restart } = usePingStream(scope, ping);
  return (
    <section
      className="console-screen"
      data-route="ping"
      aria-label={`Ping · ${ping.address}`}
    >
      <header className="console-header">
        <div>
          <h1>Ping · {ping.address}</h1>
          <div>{ping.via}</div>
        </div>
        <div className="actions">
          <Button onClick={active ? stop : restart}>
            {active ? 'Parar' : 'Recomeçar'}
          </Button>
          <Button onClick={close}>Fechar</Button>
        </div>
      </header>
      <p className="console-notice">
        Não responder não significa estar offline.
      </p>
      {error && (
        <p role="alert" className="console-notice console-lost">
          {error}
        </p>
      )}
      <div className="console-body">
        <div className="console-emulator" ref={mount} />
      </div>
    </section>
  );
}

function usePingStream(
  { profile, activation }: Props['scope'],
  ping: PingScreenTarget,
) {
  const [host, mount] = useState<HTMLDivElement | null>(null);
  const [error, setError] = useState('');
  const [active, setActive] = useState(true);
  const [revision, setRevision] = useState(0);
  const connectionRef = useRef<ReturnType<typeof openPing>>(undefined);

  useEffect(() => {
    if (!host) return;
    const console = createEmulator(host, true);
    const { emulator } = console;
    emulator.writeln(`> ping ${ping.address}`);
    emulator.writeln(
      ' SEQ  HOST                             SIZE  TTL  TIME  STATUS',
    );
    const connection = openPing({
      scope: { profile, activation },
      target: ping.target,
      consume: (data) => emulator.write(fromBase64(data)),
      reportError: setError,
    });
    connectionRef.current = connection;
    void connection.done
      .catch((cause: unknown) => {
        if (!connection.closed())
          setError(
            cause instanceof Error ? cause.message : 'O ping foi interrompido.',
          );
      })
      .finally(() => {
        if (!connection.closed()) setActive(false);
      });
    const win = host.ownerDocument.defaultView;
    win?.addEventListener('pagehide', connection.close);
    return () => {
      win?.removeEventListener('pagehide', connection.close);
      connection.close();
      console.dispose();
    };
  }, [host, ping, revision, profile, activation]);

  const stop = () =>
    void connectionRef.current?.stop().catch(() => {
      connectionRef.current?.close();
      setActive(false);
      setError('O ping foi interrompido.');
    });
  const restart = () => {
    setError('');
    setActive(true);
    setRevision((n) => n + 1);
  };
  return { mount, error, active, stop, restart };
}

type PingStream = { id: string; disposed: boolean; stopping: boolean };

function openPing(options: Omit<Run, 'stream'>) {
  const stream: PingStream = { id: '', disposed: false, stopping: false };
  const done = Promise.resolve().then(() => runPing({ ...options, stream }));
  return {
    done,
    closed: () => stream.disposed,
    stop: async () => {
      stream.stopping = true;
      if (stream.id && !(await consoleAPI.send(stream.id, { kind: 'stop' })))
        throw Error('ping cancel failed');
    },
    close: () => {
      stream.disposed = true;
      if (stream.id) void consoleAPI.close(stream.id).catch(() => undefined);
    },
  };
}

type Run = {
  scope: Props['scope'];
  target: PingTarget;
  consume: (data: string) => void;
  reportError: (message: string) => void;
  stream: PingStream;
};

async function runPing({ scope, target, consume, reportError, stream }: Run) {
  while (!stream.disposed && !stream.stopping) {
    const opened = await consoleAPI.ping(
      scope.profile,
      scope.activation,
      target,
    );
    if (!opened.id) {
      if (opened.code !== 'COLLECTOR_UNAVAILABLE')
        throw Error(pingError(opened.code));
      if (!stream.disposed && !stream.stopping) {
        reportError(pingError(opened.code));
        await waitForCollectorPing();
      }
      continue;
    }
    if (stream.disposed || stream.stopping) {
      await consoleAPI.close(opened.id);
      return;
    }
    reportError('');
    stream.id = opened.id;
    let result;
    try {
      result = await readPing(stream, consume);
    } catch (error) {
      await consoleAPI.close(opened.id);
      throw error;
    } finally {
      stream.id = '';
    }
    if (result.collectorLost) {
      if (!stream.disposed && !stream.stopping) {
        reportError(pingError('COLLECTOR_UNAVAILABLE'));
        await waitForCollectorPing();
      }
      continue;
    }
    if (!result.retry || !target.ap) return;
  }
}

function waitForCollectorPing() {
  return new Promise<void>((resume) => setTimeout(resume, 2000));
}

async function readPing(stream: PingStream, consume: (data: string) => void) {
  let hasOutput = false;
  while (!stream.disposed) {
    const event = await consoleAPI.next(stream.id);
    if (stream.disposed) break;
    if (event.kind === 'ended') {
      if (!event.code || ['OK', 'CANCELLED'].includes(event.code))
        return { retry: false };
      if (event.code === 'COLLECTOR_UNAVAILABLE')
        return { retry: false, collectorLost: true };
      if (event.code === 'DEADLINE_EXCEEDED' && hasOutput)
        return { retry: true };
      throw Error(pingError(event.code));
    }
    if (event.kind === 'output' && event.data) {
      hasOutput = true;
      consume(event.data);
    }
  }
  return { retry: false };
}

function pingError(code: string) {
  switch (code) {
    case 'COLLECTOR_UNAVAILABLE':
      return 'Coletor sem resposta.';
    case 'COLLECTOR_RELAY_LIMIT':
      return 'O coletor recusou a conexão porque atingiu o limite.';
    case 'DEADLINE_EXCEEDED':
      return 'O prazo para executar o ping se esgotou.';
    case 'BUSY':
      return 'Já há um ping em andamento.';
    case 'PING_CONTEXT_UNAVAILABLE':
      return 'O concentrador não informou o contexto necessário para o ping.';
    case 'PING_SESSION_CHANGED':
      return 'A sessão mudou. Abra a ficha novamente antes de repetir o ping.';
    default:
      return 'Não foi possível executar o ping.';
  }
}
