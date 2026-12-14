import { render, screen, within } from '@testing-library/react';
import { expect, it, vi } from 'vitest';
import { pppoeAPI } from '../../platform/wails/presentation';
import {
  sessionDevice,
  sessionPP,
  sessionRows,
} from '../../shared/testing/session-account-fixture';
import { SessionHistory } from './session-history';

vi.mock('../../platform/wails/presentation', async () =>
  (await import('../../shared/testing/presentation-mock')).presentationMock(),
);

it('shows the reason and an em dash for a drop without an observed start', async () => {
  vi.mocked(pppoeAPI.history).mockResolvedValue(
    sessionPP({
      total: 1,
      history: [
        {
          id: 1,
          kind: 'session',
          device_id: sessionDevice.id,
          login: 'primeiro',
          connected_at: '',
          disconnected_at: '2026-11-20T21:03:38Z',
          reason: 'A CPE parou de responder',
          row: sessionRows[0],
        },
      ],
    }),
  );
  render(
    <SessionHistory
      profile="company"
      activation="activation"
      device={sessionDevice}
      login="primeiro"
    />,
  );
  const reason = await screen.findByRole('cell', {
    name: 'A CPE parou de responder',
  });
  const cells = within(reason.closest('tr')!).getAllByRole('cell');
  expect(cells[0]).toHaveTextContent('—');
  expect(cells[1]).toHaveTextContent('20/11');
  expect(cells[2]).toHaveTextContent('—');
});
