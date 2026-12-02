export function shareInFlight<T>(maxAge?: number) {
  const pending = new Map<string, Promise<T>>();
  return (key: string, read: () => Promise<T>) => {
    const existing = pending.get(key);
    if (existing) return existing;
    const forget = () => {
      if (pending.get(key) === request) pending.delete(key);
    };
    const timer = maxAge === undefined ? undefined : setTimeout(forget, maxAge);
    const request = Promise.resolve()
      .then(read)
      .finally(() => {
        clearTimeout(timer);
        forget();
      });
    pending.set(key, request);
    return request;
  };
}
