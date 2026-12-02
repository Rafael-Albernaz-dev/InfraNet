const warningSeconds = 3;
export const SCREEN_READ_DEADLINE_MS = 15_000;
const deadlineSeconds = SCREEN_READ_DEADLINE_MS / 1000;

export type ScreenReadStatus = {
  elapsed: number;
  timedOut: boolean;
  retry: () => void;
};

export function screenReadProgress(elapsed: number) {
  return { elapsed, timedOut: elapsed >= deadlineSeconds };
}

export function startScreenRead<T>(
  read: (signal: AbortSignal) => Promise<T>,
  progress: (elapsed: number) => void,
) {
  const controller = new AbortController();
  const { signal } = controller;
  const started = performance.now();
  const result = Promise.race([
    (async () => read(signal))(),
    new Promise<undefined>((resolve) =>
      signal.addEventListener('abort', () => resolve(undefined), {
        once: true,
      }),
    ),
  ]);
  let seconds = 0;
  const clock = setInterval(() => {
    seconds = Math.max(
      seconds + 1,
      Math.floor((performance.now() - started) / 1000),
    );
    if (seconds >= warningSeconds && seconds < deadlineSeconds)
      progress(seconds);
  }, 1000);
  const deadline = setTimeout(() => {
    progress(deadlineSeconds);
    controller.abort();
  }, SCREEN_READ_DEADLINE_MS);
  return {
    stop: () => controller.abort(),
    result: result.finally(() => {
      clearInterval(clock);
      clearTimeout(deadline);
    }),
    signal,
  };
}
