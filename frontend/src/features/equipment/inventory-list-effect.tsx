import type { Group } from './groups';
import {
  NetworkPulse,
  type NetworkPulseInput,
  type NetworkPulseReading,
} from './network-pulse-context';
import {
  useContext,
  useEffect,
  type Dispatch,
  type SetStateAction,
} from 'react';
import type { Device } from './equipment-api';
import { equipmentAPI as api, equipmentMessage } from './equipment-api';
import { useScreenActive } from '../../shared/screen-visibility';
import { useScreenRead } from '../../shared/hooks/use-screen-read';
import { isTransientRead } from '../../shared/read-retry';
type UseDeviceListEffectProps = {
  inventoryNode: HTMLElement | null;
  profile: string;
  activation: string;
  search: string;
  cursor: number;
  inactive: boolean;
  roleFilter: string;
  blockFilter: string;
  modelFilter: string;
  stateFilter: string;
  setPulseReading: Dispatch<SetStateAction<NetworkPulseReading>>;
  setBlocks: Dispatch<SetStateAction<string[]>>;
  setGroups: Dispatch<SetStateAction<Group[]>>;
  setModels: Dispatch<SetStateAction<string[]>>;
  connected: boolean;
  refresh: number;
  onTotal?: (context: string, total: number) => void;
  setListError: (v: string) => void;
  setDevices: Dispatch<SetStateAction<Device[]>>;
  setSelected: React.Dispatch<React.SetStateAction<Device | undefined>>;
  setTotal: (v: number) => void;
  setNext: (v: number) => void;
  setVault: (v: boolean) => void;
  setReady: (v: boolean) => void;
};

function pulseFromListData(
  data: NonNullable<Awaited<ReturnType<typeof api.list>>['data']>,
): NetworkPulseReading {
  return {
    network: data.pulse_network || '',
    since: data.pulse_network_since || '',
    reason: data.pulse_reason || '',
    reasonInterface: data.pulse_reason_interface || '',
    online: data.pulse_online || 0,
  };
}

function sameList<T>(previous: T[], next: T[]) {
  return (
    previous.length === next.length &&
    JSON.stringify(previous) === JSON.stringify(next)
  );
}

function applyInventoryList<T>(set: Dispatch<SetStateAction<T[]>>, list: T[]) {
  set((previous) => (sameList(previous, list) ? previous : list));
}

function applyListData(
  p: UseDeviceListEffectProps,
  data: NonNullable<Awaited<ReturnType<typeof api.list>>['data']>,
  publish: (pulse: NetworkPulseInput) => void,
) {
  p.setListError('');
  const list = data.devices || [];
  applyInventoryList(p.setDevices, list);
  p.setSelected((previous) => selectedInventoryLabels(previous, list));
  const reading = pulseFromListData(data);
  p.setPulseReading((previous) =>
    JSON.stringify(previous) === JSON.stringify(reading) ? previous : reading,
  );
  publish(reading);
  applyInventoryList(p.setBlocks, data.blocks || []);
  applyInventoryList(p.setGroups, data.groups || []);
  applyInventoryList(p.setModels, data.models || []);
  const total = data.total_devices ?? list.length;
  p.setTotal(total);
  p.onTotal?.([p.profile, p.activation].join('|'), total);
  p.setNext(data.next_cursor);
  p.setVault(data.vault_available);
  p.setReady(true);
}

async function readList(
  p: UseDeviceListEffectProps,
  current: () => boolean,
  publish: (pulse: NetworkPulseInput) => void,
) {
  try {
    const r = await api.list(p.profile, p.activation, '', 0, false, {
      all: true,
      role: '',
      block: '',
      block_empty: false,
      model: '',
    });
    if (!current()) return;
    if (isTransientRead(r.code)) return 'retry' as const;
    if (r.code === 'SERVICE_UNAVAILABLE') {
      p.setListError(equipmentMessage(r.code));
      return 'retry' as const;
    }
    if (r.code !== 'OK' || !r.data)
      return p.setListError(equipmentMessage(r.code));
    applyListData(p, r.data, publish);
  } catch {
    if (!current()) return;
    p.setListError(equipmentMessage('SERVICE_UNAVAILABLE'));
    return 'retry' as const;
  }
}
export function useDeviceListEffect(p: UseDeviceListEffectProps) {
  const active = useScreenActive();
  const { publish, register } = useContext(NetworkPulse);
  useEffect(() => {
    if (active && p.inventoryNode && p.profile && p.connected)
      return register();
  }, [active, p.inventoryNode, p.profile, p.connected, register]);
  return useScreenRead({
    doc: p.inventoryNode?.ownerDocument,
    enabled: Boolean(p.profile && p.connected),
    scope: JSON.stringify([p.profile, p.activation, p.refresh]),
    cadence: 5000,
    keepFreshOnResume: true,
    read: (current) => readList(p, current, publish),
  });
}

const pulseFields = [
  'state',
  'since',
  'last_reply',
  'checked_at',
  'latency_ms',
  'loss_percent',
] as const;

function pulseEqual(a?: Device['pulse'], b?: Device['pulse']) {
  return pulseFields.every((field) => a?.[field] === b?.[field]);
}

function liveEqual(previous: Device, latest: Device) {
  const a = previous.live;
  const b = latest.live;
  return (
    a?.at === b?.at &&
    a?.cpu === b?.cpu &&
    a?.clients === b?.clients &&
    a?.uptime_seconds === b?.uptime_seconds &&
    a?.fault === b?.fault
  );
}

function selectedInventoryLabels(
  previous: Device | undefined,
  devices: Device[],
) {
  if (!previous) return previous;
  const latest = devices.find(
    (device) =>
      device.id === previous.id && device.revision === previous.revision,
  );
  if (!latest) return previous;
  const isConcentrator = previous.role === 'concentrator';
  if (
    sameInventoryLabels(previous, latest) &&
    (!isConcentrator || liveEqual(previous, latest))
  )
    return previous;
  return {
    ...previous,
    name: latest.name,
    identity: latest.identity,
    group_id: latest.group_id,
    group_path: latest.group_path,
    pulse: latest.pulse,
    live: isConcentrator ? latest.live : previous.live,
    access_failure: latest.access_failure,
  };
}

function sameInventoryLabels(previous: Device, latest: Device) {
  return (
    previous.name === latest.name &&
    previous.identity === latest.identity &&
    previous.group_id === latest.group_id &&
    previous.group_path === latest.group_path &&
    pulseEqual(previous.pulse, latest.pulse) &&
    previous.access_failure?.code === latest.access_failure?.code &&
    previous.access_failure?.at === latest.access_failure?.at
  );
}
