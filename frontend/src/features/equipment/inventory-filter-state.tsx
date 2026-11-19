import { useState } from 'react';
import type { Group } from './groups';
import {
  emptyNetworkPulse,
  type NetworkPulseReading,
} from './network-pulse-context';

export function useInventoryFilterState() {
  const [groups, setGroups] = useState<Group[]>([]);
  const [stateFilter, setStateFilter] = useState('');
  const [pulseReading, setPulseReading] =
    useState<NetworkPulseReading>(emptyNetworkPulse);
  const [roleFilter, setRoleFilter] = useState('');
  const [blockFilter, setBlockFilter] = useState('');
  const [modelFilter, setModelFilter] = useState('');
  const [blocks, setBlocks] = useState<string[]>([]);
  const [models, setModels] = useState<string[]>([]);
  return {
    groups,
    setGroups,
    stateFilter,
    setStateFilter,
    pulseReading,
    setPulseReading,
    roleFilter,
    setRoleFilter,
    blockFilter,
    setBlockFilter,
    modelFilter,
    setModelFilter,
    blocks,
    setBlocks,
    models,
    setModels,
  };
}
