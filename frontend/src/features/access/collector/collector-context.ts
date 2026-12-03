import { createContext, useContext } from 'react';
import type { CollectorStatus } from '../../../platform/wails/collector';

export const localCollector: CollectorStatus = {
  code: 'OK',
  host: '',
  selected: false,
  connected: false,
  migration_open: false,
  last_response: '',
  migrated_at: '',
  version: '',
  equipment_count: 0,
  collection_age: -1,
};

export const CollectorContext = createContext<{
  status: CollectorStatus;
  account: string;
  technician: boolean;
  update: (status: CollectorStatus) => void;
}>({
  status: localCollector,
  account: '',
  technician: false,
  update: () => {},
});

export function useCollector() {
  return useContext(CollectorContext);
}

export function collectorClock(value: string) {
  if (!value || value.startsWith('0001-')) return '—';
  return new Date(value).toLocaleTimeString('pt-BR', {
    hour: '2-digit',
    minute: '2-digit',
  });
}

export function collectorDate(value: string) {
  if (!value || value.startsWith('0001-')) return '—';
  return new Date(value)
    .toLocaleString('pt-BR', {
      day: '2-digit',
      month: '2-digit',
      hour: '2-digit',
      minute: '2-digit',
    })
    .replace(', ', ' ');
}
