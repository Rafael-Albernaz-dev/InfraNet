import { ListEvents } from '../../../wailsjs/infradesktop/internal/adapters/presentation/app';
import type * as equipment from '../../../wailsjs/infradesktop/internal/modules/equipment/models';

export type EventPeriod = '24h' | '7d' | '30d' | '1y';
export type EventsQueryInput = {
  period?: EventPeriod;
  device_id?: string;
  kind?: string;
  source?: string;
  offset?: number;
  limit?: number;
};
export type EventRow = {
  device_id: string;
  device: string;
  kind: string;
  subject: string;
  started_at: string;
  ended_at: string;
  before: string;
  after: string;
  reason: string;
  source: string;
  count?: number;
};
export type EventDevice = {
  id: string;
  name: string;
};
export type EventsView = {
  rows: EventRow[];
  total: number;
  more?: boolean;
  at?: string;
  devices?: EventDevice[];
};
export type EventsResult = {
  code: string;
  profile_id: string;
  activation_id: string;
  data?: EventsView;
};

export const eventsAPI = {
  list: (
    profile: string,
    activation: string,
    input: EventsQueryInput,
  ): Promise<EventsResult> =>
    ListEvents(
      profile,
      activation,
      input as equipment.EventsInput,
    ) as Promise<EventsResult>,
};
