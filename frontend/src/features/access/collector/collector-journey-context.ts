import { createContext, useContext } from 'react';

export type CollectorJourney =
  'admin' | 'company' | 'invite' | 'update' | 'migrate';

export const CollectorJourneyContext = createContext<{
  open: (journey: CollectorJourney) => void;
} | null>(null);

export function useCollectorJourney() {
  return useContext(CollectorJourneyContext);
}
