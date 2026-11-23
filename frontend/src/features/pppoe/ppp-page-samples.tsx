import { DevicePageSampler } from './ppp-device-sampler';
import { useCallback, useState } from 'react';
import type { PPPEntry } from '../../platform/wails/presentation';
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
  const session = e.session;
  if (!session || session.state === 'OFFLINE') return e;
  const r = validSampleRow(sample, session.row_id);
  const cached = lastRates[session.row_id];
  if (!r && !cached) return e;
  return {
    ...e,
    session: {
      ...session,
      download: r?.download ?? cached?.download ?? session.download,
      upload: r?.upload ?? cached?.upload ?? session.upload,
    },
  };
}

function validSampleRow(sample: PageSample | undefined, rowID: string) {
  if (sample?.error) return undefined;
  return sample?.result?.rows.find((row) => row.row_id === rowID);
}
