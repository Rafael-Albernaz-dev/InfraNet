import { useCallback, useEffect, useRef, useState } from 'react';
import type { Terminal } from './console-emulator';
import { consoleAPI, type TerminalInfo } from '../../platform/wails/console';
import { RadioCodes } from '../equipment/radio-contract';
import { base64, createEmulator, fromBase64 } from './console-emulator';

type Scope = { profile: string; activation: string };
type Credentials = { user: string; password?: string };
type View = {
  info?: TerminalInfo;
  openedAt: number;
  idle: boolean;
  closed?: string;
  closedAt: number;
};
type Channel = {
  emulator?: Terminal;
  stream: string;
  generation: number;
  pending: Promise<void>;
};
type Input = Parameters<typeof consoleAPI.send>[1];
const initial: View = { openedAt: 0, idle: false, closedAt: 0 };

function dispatchInput(channel: Channel, input: Input) {
  const id = channel.stream;
  if (!id) return;
  channel.pending = channel.pending
    .then(async () => {
      if (channel.stream === id) await consoleAPI.send(id, input);
    })
    .catch(() => undefined);
}

function enqueueText(channel: Channel, text: string) {
  const bytes = new TextEncoder().encode(text);
  for (let offset = 0; offset < bytes.length; offset += 16384) {
    const data = base64(bytes.subarray(offset, offset + 16384));
    dispatchInput(channel, { kind: 'input', data });
  }
}

function attachConsole(host: HTMLDivElement, channel: Channel) {
  const console = createEmulator(host);
  const { emulator } = console;
  channel.emulator = emulator;
  const data = emulator.onData((text) => enqueueText(channel, text));
  const binary = emulator.onBinary((text) =>
    dispatchInput(channel, { kind: 'input', data: btoa(text) }),
  );
  const resize = emulator.onResize(({ cols, rows }) =>
    dispatchInput(channel, { kind: 'resize', columns: cols, rows }),
  );
  emulator.focus();
  return () => {
    data.dispose();
    binary.dispose();
    resize.dispose();
    console.dispose();
    channel.emulator = undefined;
  };
}

function closeChannel(channel: Channel) {
  channel.generation++;
  const id = channel.stream;
  channel.stream = '';
  if (id) void consoleAPI.close(id).catch(() => undefined);
  return channel.generation;
}

function useTerminalTransport(
  { profile, activation }: Scope,
  device: string,
  requested?: string,
) {
  const [host, mount] = useState<HTMLDivElement | null>(null);
  const [view, update] = useState(initial);
  const channelRef = useRef<Channel>({
    stream: '',
    generation: 0,
    pending: Promise.resolve(),
  });
  useEffect(() => {
    if (host) return attachConsole(host, channelRef.current);
  }, [host]);

  const stop = useCallback(() => {
    closeChannel(channelRef.current);
  }, []);
  const connect = useCallback(
    async ({ user, password = '' }: Credentials) => {
      const channel = channelRef.current;
      const generation = closeChannel(channel);
      update(initial);
      const active = () => channel.generation === generation;
      try {
        const opened = await consoleAPI.open(
          profile,
          activation,
          device,
          user,
          password,
        );
        password = '';
        if (opened.id) {
          await runChannel(opened.id, channel, active, update);
        } else if (active()) {
          update((prev) => ended(prev, opened.code));
        }
      } catch {
        if (active()) update((prev) => ended(prev, 'SERVICE_UNAVAILABLE'));
      }
    },
    [profile, activation, device],
  );

  useEffect(() => {
    if (!host) return;
    let active = true;
    queueMicrotask(() => {
      if (active && requested === undefined) void connect({ user: '' });
    });
    const win = host.ownerDocument.defaultView;
    win?.addEventListener('pagehide', stop);
    return () => {
      active = false;
      win?.removeEventListener('pagehide', stop);
      stop();
    };
  }, [connect, host, requested, stop]);

  return {
    mount,
    view,
    connect,
    focus: () => channelRef.current.emulator?.focus(),
    keepOpen: () => dispatchInput(channelRef.current, { kind: 'continue' }),
  };
}

function ended(prev: View, code: string): View {
  return { ...prev, idle: false, closed: code, closedAt: Date.now() };
}

async function runChannel(
  id: string,
  channel: Channel,
  active: () => boolean,
  update: React.Dispatch<React.SetStateAction<View>>,
) {
  if (!active()) {
    await consoleAPI.close(id);
    return;
  }
  channel.stream = id;
  try {
    const code = await drain(id, channel, active, update);
    if (active()) update((prev) => ended(prev, code));
  } finally {
    if (channel.stream === id) channel.stream = '';
    await consoleAPI.close(id);
  }
}

async function drain(
  id: string,
  channel: Channel,
  active: () => boolean,
  update: React.Dispatch<React.SetStateAction<View>>,
) {
  while (active()) {
    const event = await consoleAPI.next(id);
    if (!active() || event.kind === 'ended')
      return event.code || RadioCodes.SSH_CONNECTION_LOST;
    if (event.kind === 'output' && event.data)
      channel.emulator?.write(fromBase64(event.data));
    if (event.kind === 'ready') {
      update((prev) => ({ ...prev, info: event.info, openedAt: Date.now() }));
      const em = channel.emulator;
      if (em)
        dispatchInput(channel, {
          kind: 'resize',
          columns: em.cols,
          rows: em.rows,
        });
    }
    if (event.kind === 'idle' || event.kind === 'active') {
      update((prev) => ({ ...prev, idle: event.kind === 'idle' }));
    }
  }
  return 'CANCELLED';
}

export function useTerminalSession(
  scope: Scope,
  device: string,
  requested?: string,
) {
  const transport = useTerminalTransport(scope, device, requested);
  const [signIn, setSignIn] = useState<Credentials>();
  const [user, setUser] = useState(requested);
  const [dismissed, setDismissed] = useState(false);
  const login =
    signIn ||
    (requested !== undefined && !dismissed ? { user: requested } : undefined);
  const cancelSignIn = () => {
    setSignIn(undefined);
    setDismissed(true);
    transport.focus();
  };
  const submit = (next: string, password: string) => {
    cancelSignIn();
    setUser(next);
    void transport.connect({ user: next, password });
  };
  const reconnect = () => {
    if (user) setSignIn({ user });
    else void transport.connect({ user: '' });
  };
  return {
    ...transport.view,
    mount: transport.mount,
    keepOpen: transport.keepOpen,
    connected: transport.view.openedAt > 0 && !transport.view.closed,
    signIn: login,
    submit,
    cancelSignIn,
    useOther: () => setSignIn({ user: user || '' }),
    reconnect,
  };
}
