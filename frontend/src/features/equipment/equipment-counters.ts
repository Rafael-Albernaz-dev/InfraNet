import { shareInFlight } from '../../shared/in-flight';
import { equipmentAPI } from './equipment-api';

const shareCounters =
  shareInFlight<Awaited<ReturnType<typeof equipmentAPI.counters>>>();

export function readEquipmentCounters(profile: string, activation: string) {
  return shareCounters(JSON.stringify([profile, activation]), () =>
    equipmentAPI.counters(profile, activation),
  );
}
