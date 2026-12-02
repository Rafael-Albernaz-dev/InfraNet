import { DevicePageSampler } from './ppp-device-sampler';
import { useCallback, useMemo } from 'react';
import type { PPPEntry } from '../../platform/wails/presentation';
import type { PageSample } from './pppoe-sessions-view';
import { createSessionRateStore } from './session-rate-store';
export type Input = {
  profile: string;
  activation: string;
  entries: PPPEntry[];
  active: boolean;
};
export function usePPPPageSamples(p: Input) {
  const scope = JSON.stringify([p.profile, p.activation]);
  const rates = useMemo(() => createSessionRateStore(scope), [scope]);
  const receive = useCallback(
    (device: string, sample: PageSample) => {
      if (!sample.error && sample.result?.rows?.length)
        rates.publish(device, sample.result.rows);
    },
    [rates],
  );
  const groups = new Map<string, PPPEntry[]>();
  for (const e of p.entries)
    if (e.session) {
      const rows = groups.get(e.device_id) || [];
      rows.push(e);
      groups.set(e.device_id, rows);
    }
  const samplers = p.active
    ? Array.from(groups, ([device, entries]) => (
        <DevicePageSampler
          key={device}
          {...p}
          device={device}
          entries={entries}
          publish={receive}
        />
      ))
    : null;
  return { entries: p.entries, samplers, rates };
}
