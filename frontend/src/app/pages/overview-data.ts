import { RadioRoles } from '../../features/equipment/radio-contract';
import { useState } from 'react';
import { useScreenRead } from '../../shared/hooks/use-screen-read';
import {
  equipmentAPI,
  type Device,
} from '../../features/equipment/equipment-api';
import { equipmentDisplayState } from '../../features/equipment/equipment-access-state';
import { pppCatalogAPI } from '../../platform/wails/ppp-catalog';
import { readRadioOverview } from '../../features/equipment/overview-radio';
import type { EventRow } from '../../platform/wails/events';
import { readCriticalOrOpen } from '../../features/monitoring/priority-events';

export type OverviewScope = {
  profile: string;
  activation: string;
  connected: boolean;
};
type Summary = {
  apByCpe?: Map<string, string>;
  apLimits?: Map<string, number>;
  devices?: Device[];
  ppp?: { online: number; offline: number };
  events?: EventRow[];
  eventTotal?: number;
  at: string;
};

async function readPriorityEvents(
  profile: string,
  activation: string,
  current: () => boolean,
) {
  const response = await readCriticalOrOpen(
    profile,
    activation,
    { period: '24h', limit: 6 },
    current,
  );
  const data = scopedData(response, profile, activation);
  return data ? { events: data.rows, eventTotal: data.total } : {};
}

function scopedData<T>(
  result:
    | { code: string; profile_id: string; activation_id: string; data?: T }
    | undefined,
  profile: string,
  activation: string,
) {
  if (
    result?.code === 'OK' &&
    result.profile_id === profile &&
    result.activation_id === activation
  )
    return result.data;
}

export function useOverview(p: OverviewScope, root: HTMLElement | null) {
  const { profile, activation, connected } = p;
  const key = JSON.stringify([profile, activation]);
  const [stored, setStored] = useState<{ key: string; value: Summary }>();
  useScreenRead({
    doc: root?.ownerDocument,
    enabled: Boolean(root && profile && connected),
    scope: key,
    cadence: 5000,
    read: async (current) => {
      const [list, summary, events] = await Promise.all([
        equipmentAPI
          .list(profile, activation, '', 0, false, {
            all: true,
            role: '',
            block: '',
            block_empty: false,
            model: '',
          })
          .catch(() => undefined),
        pppCatalogAPI.summary(profile, activation, '').catch(() => undefined),
        readPriorityEvents(profile, activation, current).catch(() => ({})),
      ]);
      if (!current()) return;
      const devices = scopedData(list, profile, activation)?.devices;
      const ppp = scopedData(summary, profile, activation);
      const counts = ppp?.sources?.length ? ppp.summary : undefined;
      const candidates = (devices || []).filter(
        (d) =>
          (d.role === RadioRoles.ap && d.radio_summary?.clients != null) ||
          (d.role === RadioRoles.cpe && equipmentDisplayState(d) === 'OFFLINE'),
      );
      const radio = await readRadioOverview(
        candidates,
        { profile, activation },
        current,
      );
      if (!current()) return;
      setStored({
        key,
        value: {
          devices,
          ...radio,
          ppp: counts && { online: counts.online, offline: counts.offline },
          at: new Date().toISOString(),
          ...events,
        },
      });
    },
  });
  return connected && stored?.key === key ? stored.value : undefined;
}

export function overviewDevices(
  devices: Device[] | undefined,
  apByCpe?: Map<string, string>,
) {
  const active =
    devices?.filter(
      (d) => d.active && !(Date.parse(d.maintenance?.until || '') > Date.now()),
    ) || [];
  const infra = active.filter((d) => d.role !== RadioRoles.cpe);
  const offline = infra.filter((d) => equipmentDisplayState(d) === 'OFFLINE');
  const offlineIDs = new Set(offline.map((d) => d.id));
  const cpes = active.filter((d) => d.role === RadioRoles.cpe);
  const cpeOffline = cpes.filter(
    (d) =>
      equipmentDisplayState(d) === 'OFFLINE' &&
      !offlineIDs.has(apByCpe?.get(d.id) || ''),
  );
  const concentrators = infra
    .filter((d) => d.role === 'concentrator')
    .sort(
      (a, b) =>
        (b.pppoe?.online ?? -1) - (a.pppoe?.online ?? -1) ||
        a.name.localeCompare(b.name),
    );
  const seen = infra.some((d) => equipmentDisplayState(d));
  return {
    infra,
    offline,
    cpes,
    cpeOffline,
    concentrators,
    seen,
    online: infra.filter((d) => equipmentDisplayState(d) === 'ONLINE').length,
  };
}
