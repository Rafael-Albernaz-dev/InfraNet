import { ListEvents } from '../../../wailsjs/infradesktop/internal/adapters/presentation/app';
import type * as equipment from '../../../wailsjs/infradesktop/internal/modules/equipment/models';

export type EventPeriod = '24h' | '7d' | '30d' | '1y';
export type EventSeverity = 'critical' | 'medium' | 'low';
export type EventCounts = Record<EventSeverity | 'open', number>;
export type EventEvidence = { at: string; source: string; summary: string };

export type EventsQueryInput = {
  period?: EventPeriod;
  device_id?: string;
  kind?: string;
  source?: string;
  subject?: string;
  priority?: EventSeverity[];
  open_only?: boolean;
  event_id?: string;
  offset?: number;
  limit?: number;
};
export type EventChange = { item: string; before?: string; after?: string };
export type EventDetail = {
  certainty?: string;
  summary?: string;
  cause?: { label: string; text: string; checks?: string[] };
  timeline?: { at: string; action: string; detail?: string }[];
  clients_note?: string;
  client_samples?: { login: string; status: string; ap: string }[];
};

export type EventRow = {
  changes?: EventChange[];
  details?: EventDetail;
  event_id?: string;
  type?: string;
  severity?: EventSeverity;
  severity_reason?: string;
  state?: 'open' | 'closed' | 'point';
  clients?: number | null;
  clients_basis?: string;
  subject_kind?: string;
  last_seen_at?: string;
  log_available?: boolean;
  evidence?: EventEvidence[];
  earlier?: {
    started_at: string;
    ended_at: string;
    before: string;
    after: string;
  }[];
  reason_text?: string;
  confidence?: string;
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
  counts?: EventCounts;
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
