import { expect, it } from 'vitest';
import type { EventRow } from '../../platform/wails/events';
import { eventDetailText } from './events-format';

it('shows the local clock times at both ends of a real router log gap', () => {
  const row: EventRow = {
    device_id: 'ap-synthetic',
    device: 'AP Sul',
    kind: 'LOG_GAP',
    subject: '',
    started_at: new Date(2026, 11, 10, 8, 30).toISOString(),
    ended_at: '',
    before: new Date(2026, 11, 10, 8, 2).toISOString(),
    after: new Date(2026, 11, 10, 8, 28).toISOString(),
    reason: '',
    source: 'router_log',
  };
  expect(eventDetailText(row)).toBe('Faltam linhas entre 08:02 e 08:28');
});
