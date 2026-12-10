import type { usePPPoEState } from './pppoe-state';
import type { ReadingUpdateStatus } from '../equipment/reading-update-state';
type State = ReturnType<typeof usePPPoEState>;
export function observationReadingStatus(
  s: State,
  disabled: boolean,
): ReadingUpdateStatus {
  const sessions = s.tab === 'sessions';
  return {
    refreshing: sessions && Boolean(s.job),
    error: sessions ? savedPageError(s) : undefined,
    code: s.pageFailure || s.collectionFailure?.code,
    retry: s.pageFailure ? s.pageRead.retry : s.update,
    disabled,
  };
}
function savedPageError(s: State) {
  return s.pageFailure ? 'Falhou a leitura salva' : s.collectionFailure?.reason;
}
export function showSeparatePPPoEError(s: State) {
  return (
    s.error &&
    !(s.tab === 'sessions' && s.error === s.collectionFailure?.reason)
  );
}
