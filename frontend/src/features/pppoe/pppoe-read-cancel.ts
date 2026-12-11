import type { ReadContext } from './pppoe-read-lifecycle';
import { currentRead, validRead } from './pppoe-read-lifecycle';
import { ppReadMessage } from './pppoe-context-actions';
import { pppoeReadAPI as api } from '../../platform/wails/presentation';
const lostCodes = [
  'DEADLINE_EXCEEDED',
  'SERVICE_UNAVAILABLE',
  'COLLECTOR_UNAVAILABLE',
];
// The collector keeps an abandoned read for a minute, and it admits one per
// device. A view that is gone repeats a lost cancel once, after the burst that
// delayed it, so the next one can start.
export async function cancelAbandoned(
  p: { profile: string; activation: string; deviceId: string },
  id: string,
  op: string,
) {
  for (let attempt = 1; ; attempt++) {
    let code = 'SERVICE_UNAVAILABLE';
    try {
      const r = id
        ? await api.cancel(p.profile, p.activation, id)
        : await api.cancelOperation(p.profile, p.activation, p.deviceId, op);
      code = r?.code;
    } catch {
      // ignored: the lost cancel is repeated below.
    }
    if (attempt === 2 || !lostCodes.includes(code)) return;
    await new Promise((resolve) => setTimeout(resolve, 3000));
  }
}
export async function releaseRead(c: ReadContext, operator = false) {
  const l = c.life.current,
    p = c.latest.current,
    id = l.activeJob,
    op = l.operation;
  clearTimeout(l.renewalTimer);
  l.renewalTimer = undefined;
  clearTimeout(l.pollTimer);
  const g = ++l.generation;
  if (!id && !op) return true;
  const r = id
    ? await (operator && p.traffic ? api.stop : api.cancel)(
        p.profile,
        p.activation,
        id,
      )
    : await api.cancelOperation(p.profile, p.activation, p.device.id, op);
  if (!currentRead(c, g)) return false;
  if (!validRead(p, r) || r.code !== 'OK') {
    c.send({ type: 'falhou', error: ppReadMessage(r.code) });
    return false;
  }
  l.activeJob = '';
  l.operation = '';
  if (!operator) l.privateJob = '';
  return true;
}
export async function cancelRead(c: ReadContext) {
  const l = c.life.current;
  l.operatorStopped = true;
  c.send({ type: 'metadata', values: { cancelling: true } });
  try {
    if (await releaseRead(c, true)) c.send({ type: 'parado' });
  } catch {
    if (c.life.current === l && !l.disposed)
      c.send({
        type: 'falhou',
        error:
          'Cancelamento não confirmado; o prazo da leitura continua limitado.',
      });
  } finally {
    if (c.life.current === l && !l.disposed)
      c.send({ type: 'metadata', values: { cancelling: false } });
  }
}
export async function pageRead(c: ReadContext, cursor: string) {
  const p = c.latest.current,
    g = c.life.current.generation;
  c.send({ type: 'metadata', values: { pageBusy: true } });
  try {
    const r = await api.page(
      p.profile,
      p.activation,
      c.state.current.resultJob,
      cursor,
    );
    if (!currentRead(c, g)) return;
    if (!validRead(p, r) || r.code !== 'OK' || !r.data?.read) {
      c.send({ type: 'falhou', error: ppReadMessage(r.code) });
      return;
    }
    c.send({
      type: 'amostra',
      result: r.data.read,
      next: r.data.next_cursor || '',
    });
    c.send({ type: 'metadata', values: { pageCursor: cursor } });
  } catch {
    if (currentRead(c, g))
      c.send({ type: 'falhou', error: 'Página da leitura indisponível.' });
  } finally {
    if (currentRead(c, g))
      c.send({ type: 'metadata', values: { pageBusy: false } });
  }
}
