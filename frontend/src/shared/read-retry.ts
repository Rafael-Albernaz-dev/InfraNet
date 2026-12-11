export function isTransientRead(code: string | undefined) {
  return (
    code === 'DEADLINE_EXCEEDED' ||
    code === 'BUSY' ||
    code === 'COLLECTOR_UNAVAILABLE'
  );
}

export function readMatchesScope<
  T extends { code: string; profile_id?: string; activation_id?: string },
>(
  reply: T | undefined,
  profile: string,
  activation: string,
): reply is T & { code: 'OK' } {
  return (
    reply?.code === 'OK' &&
    reply.profile_id === profile &&
    reply.activation_id === activation
  );
}

export function waitForReadRetry(ms: number, signal: AbortSignal) {
  if (signal.aborted) return Promise.resolve();
  return new Promise<void>((resolve) => {
    const finish = () => {
      clearTimeout(timer);
      signal.removeEventListener('abort', finish);
      resolve();
    };
    const timer = setTimeout(finish, ms);
    signal.addEventListener('abort', finish, { once: true });
  });
}
