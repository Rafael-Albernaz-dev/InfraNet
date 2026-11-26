import type { Group } from './groups';
import {
  NetworkPulse,
  type NetworkPulseInput,
  type NetworkPulseReading,
} from './network-pulse-context';
import { useContext, useEffect } from 'react';
import type { Device } from './equipment-api';
import { equipmentAPI as api, equipmentMessage } from './equipment-api';
import { useLatestRef } from '../../shared/hooks/use-latest-ref';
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
  setPulseReading: (v: NetworkPulseReading) => void;
  setBlocks: (v: string[]) => void;
  setGroups: (v: Group[]) => void;
  setModels: (v: string[]) => void;
  connected: boolean;
  refresh: number;
  onTotal?: (context: string, total: number) => void;
  generationRef: React.MutableRefObject<number>;
  setListError: (v: string) => void;
  setDevices: (v: Device[]) => void;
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

function applyListData(
  p: UseDeviceListEffectProps,
  data: NonNullable<Awaited<ReturnType<typeof api.list>>['data']>,
  publish: (pulse: NetworkPulseInput) => void,
) {
  p.setListError('');
  const list = data.devices || [];
  p.setDevices(list);
  p.setSelected((previous) => selectedInventoryLabels(previous, list));
  const reading = pulseFromListData(data);
  p.setPulseReading(reading);
  publish(reading);
  p.setBlocks(data.blocks || []);
  p.setGroups(data.groups || []);
  p.setModels(data.models || []);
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
    if (r.code !== 'OK' || !r.data)
      return p.setListError(equipmentMessage(r.code));
    applyListData(p, r.data, publish);
  } catch {
    if (current()) p.setListError(equipmentMessage('SERVICE_UNAVAILABLE'));
  }
}
export function useDeviceListEffect(p: UseDeviceListEffectProps) {
  const { publish, register } = useContext(NetworkPulse);
  useEffect(() => {
    if (p.inventoryNode && p.profile && p.connected) return register();
  }, [p.inventoryNode, p.profile, p.connected, register]);
  const latest = useLatestRef(p);
  const { generationRef } = p;
  useEffect(() => {
    const p = latest.current;
    const doc = p.inventoryNode?.ownerDocument;
    if (!doc || !p.profile || !p.connected) return;
    let stopped = false;
    let pending = false;
    const read = () => {
      if (doc.visibilityState === 'hidden' || pending || stopped) return;
      pending = true;
      const generation = ++generationRef.current;
      const current = () => !stopped && generation === generationRef.current;
      void readList(p, current, publish).finally(() => {
        if (generation === generationRef.current) pending = false;
      });
    };
    const visibility = () => {
      ++generationRef.current;
      if (doc.visibilityState !== 'hidden') {
        pending = false;
        read();
      }
    };
    read();
    const timer = setInterval(read, 5000);
    doc.addEventListener('visibilitychange', visibility);
    return () => {
      stopped = true;
      clearInterval(timer);
      doc.removeEventListener('visibilitychange', visibility);
    };
  }, [
    latest,
    publish,
    generationRef,
    p.inventoryNode,
    p.profile,
    p.activation,
    p.connected,
    p.refresh,
    p.onTotal,
  ]);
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
