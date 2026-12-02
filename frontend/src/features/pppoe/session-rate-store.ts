import { createContext } from 'react';
import type {
  PPRate,
  PPReadResult,
  PPRow,
} from '../../platform/wails/pppoe-types';

type Rates = Pick<PPRow, 'download' | 'upload'>;

function sameRate(a: PPRate | undefined, b: PPRate | undefined) {
  return a === b || (a?.min === b?.min && a?.max === b?.max);
}

export function createSessionRateStore(scope = '') {
  const rates = new Map<string, Rates>();
  const listeners = new Map<string, Set<() => void>>();
  const key = (device: string, row: string) =>
    JSON.stringify([scope, device, row]);
  return {
    get: (device: string, row: string) => rates.get(key(device, row)),
    subscribe(device: string, row: string, listener: () => void) {
      const id = key(device, row);
      const group = listeners.get(id) ?? new Set();
      group.add(listener);
      listeners.set(id, group);
      return () => {
        group.delete(listener);
        if (!group.size) listeners.delete(id);
      };
    },
    publish(device: string, rows: PPReadResult['rows']) {
      for (const { row_id, download, upload } of rows) {
        if (!row_id || (!download && !upload)) continue;
        const id = key(device, row_id);
        const old = rates.get(id);
        if (sameRate(old?.download, download) && sameRate(old?.upload, upload))
          continue;
        rates.set(id, { download, upload });
        listeners.get(id)?.forEach((read) => read());
      }
      for (const id of rates.keys()) {
        if (rates.size <= 2000) break;
        if (!listeners.has(id)) rates.delete(id);
      }
    },
  };
}

export const SessionRates = createContext<
  ReturnType<typeof createSessionRateStore> | undefined
>(undefined);
