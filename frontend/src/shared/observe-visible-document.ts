export function observeVisibleDocument(doc: Document, start: () => () => void) {
  let stop: (() => void) | undefined;
  const sync = () => {
    if (doc.hidden || doc.visibilityState === 'hidden') {
      stop?.();
      stop = undefined;
    } else {
      stop ??= start();
    }
  };
  doc.addEventListener('visibilitychange', sync);
  sync();
  return () => {
    doc.removeEventListener('visibilitychange', sync);
    stop?.();
  };
}
