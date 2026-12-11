import { RadioModes } from '../equipment/radio-contract';
import { useEffect } from 'react';
import { useScreenActive } from '../../shared/screen-visibility';
import type { ReadContext } from './pppoe-read-lifecycle';
import { canResumeTraffic } from './pppoe-read-lifecycle';
import { cancelAbandoned, releaseRead } from './pppoe-read-cancel';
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
    { traffic, automaticLive } = c.latest.current;
  // The previous view may have cancelled its sampler while the daemon is still releasing it.
  const delays =
    code === 'BUSY' && automaticLive ? samplerHandoffDelays : retryDelays;
  if ((traffic || automaticLive) && replacedObservation.has(code)) {
    l.expiredObservation = l.targetObservation;
    c.latest.current.onObservationReplaced?.();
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
function resumeTraffic(c: ReadContext) {
  if (!canResumeTraffic(c)) return;
  void c.start(
    c.latest.current.automaticLive ? RadioModes.live : 'traffic',
    true,
  );
}
async function pauseTraffic(c: ReadContext) {
  const l = c.life.current;
  l.history = l.window || l.history;
  l.releasing = true;
  const { profile, activation, device } = c.latest.current,
    id = l.activeJob,
    op = l.operation;
  try {
    if (await releaseRead(c)) {
      l.releasing = false;
      c.send({ type: 'pausado' });
      resumeTraffic(c);
      return;
    }
  } catch {
    c.send({
      type: 'falhou',
      error: 'Falha na leitura; cancelamento não confirmado.',
    });
  }
  if ((!id && !op) || l.activeJob !== id || l.operation !== op) return;
  await cancelAbandoned({ profile, activation, deviceId: device.id }, id, op);
  // The collector ends an abandoned read by itself, so this view lets it go.
  if (l.disposed || l.activeJob !== id || l.operation !== op) return;
  l.activeJob = '';
  l.operation = '';
  l.releasing = false;
  c.send({ type: 'pausado' });
  resumeTraffic(c);
}
function syncVisibility(
  c: ReadContext,
  doc: Document,
  screenActive: boolean,
  resume: boolean,
) {
  const l = c.life.current;
  const wasHidden = l.hidden;
  l.hidden = !screenActive || doc.visibilityState === 'hidden';
  if (wasHidden && !l.hidden) l.retries = 0;
  // An unconfirmed release leaves the old read behind; release it again first.
  if (l.hidden || (resume && l.releasing)) void pauseTraffic(c);
  else if (resume) resumeTraffic(c);
}
// A screen kept behind another one counts as hidden: the collector admits one
// live read per device, and the visible screen needs it.
export function useTrafficRenewal(
  c: ReadContext,
  doc: Document | null,
  enabled: boolean,
) {
  const screenActive = useScreenActive();
  useEffect(() => {
    if (!enabled || !doc) return;
    const changed = () => syncVisibility(c, doc, screenActive, true);
    syncVisibility(c, doc, screenActive, c.life.current.hidden);
    doc.addEventListener('visibilitychange', changed);
    return () => doc.removeEventListener('visibilitychange', changed);
  }, [c, doc, enabled, screenActive]);
}
