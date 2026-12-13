import { createContext } from 'react';
import type { EventDestination } from '../../shared/event-navigation';

export const EventLogContext = createContext<EventDestination | undefined>(
  undefined,
);
