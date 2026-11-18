import { DevicePageSampler } from './ppp-device-sampler';
import { useCallback, useState } from 'react';
import type { PPPEntry, PPReadRow } from '../../platform/wails/presentation';
import type { PageSample } from './pppoe-sessions-view';
import { mergeLiveRates, type RateCache } from './live-rate-cache';
export type Input = {
  profile: string;
  activation: string;
  entries: PPPEntry[];
  active: boolean;
};
export function usePPPPageSamples(p: Input) {
  const [samples, publish] = useState<Record<string, PageSample>>({});
  const [lastRates, setLastRates] = useState<RateCache>({});
  const receive = useCallback((device: string, sample: PageSample) => {
    publish((old) => ({ ...old, [device]: sample }));
    if (!sample.error && sample.result?.rows?.length) {
      setLastRates((old) => mergeLiveRates(old, sample.result!.rows));
    }
  }, []);
  const groups = new Map<string, PPPEntry[]>();
  for (const e of p.entries)
    if (e.session) {
      const rows = groups.get(e.device_id) || [];
      rows.push(e);
      groups.set(e.device_id, rows);
    }
  const entries = p.entries.map((e) =>
    withSample(e, samples[e.device_id], lastRates),
  );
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
  return { entries, samplers };
}
function withSample(
  e: PPPEntry,
  sample: PageSample | undefined,
  lastRates: RateCache,
) {
  if (!e.session || e.session.state === 'OFFLINE') return e;
  const r =
    sample && !sample.error
      ? sample.result?.rows.find(
          (row: PPReadRow) => row.row_id === e.session?.row_id,
        )
      : undefined;
  if (r) {
    return {
      ...e,
      session: { ...e.session, download: r.download, upload: r.upload },
    };
  }
  const cached = lastRates[e.session.row_id];
  return cached
    ? {
        ...e,
        session: {
          ...e.session,
          download: cached.download,
          upload: cached.upload,
        },
      }
    : e;
}
