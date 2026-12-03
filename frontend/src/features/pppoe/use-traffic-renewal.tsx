import { RadioModes } from '../equipment/radio-contract';
import { useEffect } from 'react';
import type { ReadContext } from './pppoe-read-lifecycle';
import { canResumeTraffic } from './pppoe-read-lifecycle';
import { releaseRead } from './pppoe-read-cancel';
const replacedObservation = new Set([
  'OBSERVATION_UNAVAILABLE',
  'OBSERVATION_INCOMPATIBLE',
]);
const retryDelays = [5000, 15000, 30000];
const samplerHandoffDelays = [350, 350, 350, ...retryDelays];
export function scheduleTraffic(c: ReadContext, delay: number) {
  const l = c.life.current;
  clearTimeout(l.renewalTimer);
  l.renewalTimer = undefined;
  if (!canResumeTraffic(c)) return;
  c.send({ type: 'renovando' });
  l.renewalTimer = setTimeout(() => {
    l.renewalTimer = undefined;
    if (!canResumeTraffic(c)) return;
    void c.start(
      c.latest.current.automaticLive ? RadioModes.live : 'traffic',
      true,
    );
  }, delay);
}
export async function trafficFailed(c: ReadContext, code: string) {
  const l = c.life.current,
    g = l.generation,
    { traffic, automaticLive, rows } = c.latest.current;
  // The previous view may have cancelled its sampler while the daemon is still releasing it.
  const delays =
    code === 'BUSY' &&
    automaticLive &&
    rows.length === 1 &&
    !c.state.current.result
      ? samplerHandoffDelays
      : retryDelays;
  if ((traffic || automaticLive) && replacedObservation.has(code)) {
    l.expiredObservation = l.targetObservation;
  } else if (
    ![
      'BUSY',
      'DEADLINE_EXCEEDED',
      'SERVICE_UNAVAILABLE',
      'COLLECTOR_UNAVAILABLE',
    ].includes(code) ||
    l.retries >= delays.length
  )
    l.terminalStopped = true;
  try {
    if (!(await releaseRead(c))) return;
  } catch {
    if (l.generation === g + 1)
      c.send({
        type: 'falhou',
        error: 'Falha na leitura; cancelamento não confirmado.',
      });
    return;
  }
  c.send({ type: 'metadata', values: { job: '', pending: false } });
  if (!canResumeTraffic(c)) return;
  scheduleTraffic(c, delays[l.retries++]);
}
async function pauseTraffic(c: ReadContext) {
  c.life.current.history = c.life.current.window || c.life.current.history;
  try {
    if (await releaseRead(c)) {
      c.send({ type: 'pausado' });
      if (canResumeTraffic(c))
        void c.start(
          c.latest.current.automaticLive ? RadioModes.live : 'traffic',
          true,
        );
    }
  } catch {
    c.send({
      type: 'falhou',
      error: 'Falha na leitura; cancelamento não confirmado.',
    });
  }
}
function syncVisibility(c: ReadContext, doc: Document, resume: boolean) {
  const l = c.life.current;
  l.hidden = doc.visibilityState === 'hidden';
  if (l.hidden) void pauseTraffic(c);
  else if (resume && canResumeTraffic(c))
    void c.start(
      c.latest.current.automaticLive ? RadioModes.live : 'traffic',
      true,
    );
}
export function useTrafficRenewal(
  c: ReadContext,
  doc: Document | null,
  enabled: boolean,
) {
  useEffect(() => {
    if (!enabled || !doc) return;
    const changed = () => syncVisibility(c, doc, true);
    syncVisibility(c, doc, false);
    doc.addEventListener('visibilitychange', changed);
    return () => doc.removeEventListener('visibilitychange', changed);
  }, [c, doc, enabled]);
}
