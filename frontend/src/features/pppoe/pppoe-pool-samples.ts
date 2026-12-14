import type { PPReadResult } from '../../platform/wails/pppoe-types';
import type { ConcRequest } from './pppoe-diag-concentrator-job';

type PoolKey = Pick<
  ConcRequest,
  'profile' | 'activation' | 'deviceId' | 'revision'
>;
const ttl = 10_000;
const samples = new Map<string, PPReadResult>();
const key = (p: PoolKey) =>
  JSON.stringify([p.profile, p.activation, p.deviceId, p.revision]);

// Reuse recent pool readings within the same activation when changing tabs.
export function rememberPoolSample(p: PoolKey, result: PPReadResult) {
  if (result.scope !== 'conc-pools') return;
  const now = Date.now();
  for (const [id, sample] of samples) {
    if (now - Date.parse(sample.ended_at) > ttl) samples.delete(id);
  }
  samples.set(key(p), result);
}

export function recentPoolSample(p: PoolKey) {
  const sample = samples.get(key(p));
  return sample && Date.now() - Date.parse(sample.ended_at) <= ttl
    ? sample
    : undefined;
}
