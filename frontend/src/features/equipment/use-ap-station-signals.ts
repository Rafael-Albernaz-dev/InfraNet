import { useEffect, useMemo, useState } from 'react';
import {
  retainStationSignal,
  type RetainedStationSignal,
} from './ap-station-signal-cache';
import { useScreenRead } from '../../shared/hooks/use-screen-read';
import { radioAPI } from '../../platform/wails/radio';
import type {
  APStation,
  APStationSignal,
} from '../../platform/wails/pppoe-types';

export type SignalScope = { profile: string; activation: string };
export const stationKey = (station: APStation) => JSON.stringify(station);

const stationBatchSize = 100;

async function readStationBatch(
  { profile, activation }: SignalScope,
  stations: APStation[],
) {
  const response = await radioAPI
    .apStationSignals(profile, activation, stations)
    .catch(() => undefined);
  const belongs =
    response?.profile_id === profile &&
    response.activation_id === activation &&
    response.code === 'OK';
  return stations.map((_, i) =>
    belongs ? response.data?.ap_station_signals?.[i] : undefined,
  );
}

async function readVisibleStations(scope: SignalScope, stations: APStation[]) {
  const batches = [];
  for (let start = 0; start < stations.length; start += stationBatchSize) {
    batches.push(
      readStationBatch(scope, stations.slice(start, start + stationBatchSize)),
    );
  }
  return (await Promise.all(batches)).flat();
}

export function useAPStationSignals(
  { profile, activation }: SignalScope,
  stations: APStation[],
  doc?: Document,
) {
  const owner = JSON.stringify([profile, activation]);
  const scope = JSON.stringify([owner, stations]);
  const [sample, setSample] = useState<{
    owner: string;
    entries: SignalEntries;
  }>();
  const entries = sample?.owner === owner ? sample.entries : undefined;
  const publish = (results?: (APStationSignal | undefined)[]) => {
    const now = Date.now();
    setSample((old) => {
      const previous = old?.owner === owner ? old.entries : {};
      const next = retainedEntries(previous, now);
      stations.forEach((station, i) => {
        const key = stationKey(station);
        next[key] = retainStationSignal(next[key], results?.[i], now);
      });
      if (
        old?.owner === owner &&
        JSON.stringify(old.entries) === JSON.stringify(next)
      )
        return old;
      return { owner, entries: next };
    });
  };
  useEffect(() => {
    if (!entries || !Object.keys(entries).length) return;
    const expires = Math.min(
      ...Object.values(entries).map((sample) => sample.expires),
    );
    const timer = setTimeout(
      () => {
        const now = Date.now();
        setSample((old) =>
          old?.owner === owner
            ? { owner, entries: retainedEntries(old.entries, now) }
            : old,
        );
      },
      Math.max(0, expires - Date.now()),
    );
    return () => clearTimeout(timer);
  }, [entries, owner]);
  useScreenRead({
    doc,
    scope,
    enabled: stations.length > 0 && Boolean(profile && activation),
    cadence: 500,
    onTimeout: () => publish(),
    read: async (current) => {
      const results = await readVisibleStations(
        { profile, activation },
        stations,
      );
      if (current()) publish(results);
    },
  });
  return useMemo(
    () =>
      entries &&
      Object.fromEntries(
        Object.entries(entries).map(([key, sample]) => [key, sample.signal]),
      ),
    [entries],
  );
}

type SignalEntries = Record<string, RetainedStationSignal>;

function retainedEntries(entries: SignalEntries, now: number): SignalEntries {
  return Object.fromEntries(
    Object.entries(entries).filter(([, sample]) => sample.expires > now),
  );
}
