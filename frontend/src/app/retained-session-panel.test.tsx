import { act, render, screen } from '@testing-library/react';
import type { ComponentProps } from 'react';
import { beforeEach, expect, it, vi } from 'vitest';
import { RetainedSessionPanel } from './retained-session-panel';
import {
  NavigationControlsContext,
  type SessionDetailTab,
} from './navigation-controls';
import { ScreenVisibility } from '../shared/screen-visibility';
import {
  equipmentAPI,
  pppoeAPI,
  pppoeReadAPI,
  radioAPI,
} from '../platform/wails/presentation';
import { waitForSessionReady } from '../shared/testing/session-ready';
import {
  sessionDevice,
  sessionEnlace,
  sessionEquipment,
  sessionPP,
  sessionRows,
} from '../shared/testing/session-account-fixture';

vi.mock('../platform/wails/presentation', async () =>
  (await import('../shared/testing/presentation-mock')).presentationMock(),
);

type PanelProps = ComponentProps<typeof RetainedSessionPanel>;
type Navigation = NonNullable<
  ComponentProps<typeof NavigationControlsContext.Provider>['value']
>;
const row = { ...sessionRows[0], state: 'ONLINE' };

beforeEach(() => {
  vi.resetAllMocks();
  vi.mocked(equipmentAPI.get).mockResolvedValue(sessionEquipment);
  vi.mocked(pppoeAPI.current).mockResolvedValue(
    sessionPP({
      total: 1,
      current: {
        observation_id: 'obs',
        count: 1,
        context_omitted: true,
        provenance: { ended_at: '2026-11-06T17:02:00Z' },
        quality: { status: 'complete' },
      },
    }),
  );
  vi.mocked(pppoeAPI.detail).mockResolvedValue(
    sessionPP({ rows: [row], total: 1 }),
  );
  vi.mocked(pppoeAPI.list).mockResolvedValue(
    sessionPP({ rows: [row], total: 1 }),
  );
  vi.mocked(radioAPI.enlace).mockResolvedValue(sessionEnlace);
  vi.mocked(pppoeReadAPI.cancel).mockResolvedValue(sessionPP());
  vi.mocked(pppoeReadAPI.cancelOperation).mockResolvedValue(sessionPP());
});

// A session route carries its tab only when it is not the Summary.
function Panel({ active, tab }: { active: boolean; tab: SessionDetailTab }) {
  return (
    <NavigationControlsContext.Provider
      value={
        { sessionTab: tab, setSessionTab: () => {} } as unknown as Navigation
      }
    >
      <ScreenVisibility.Provider value={active}>
        <RetainedSessionPanel
          props={
            {
              session: {
                view: { profile_id: 'company', activation_id: 'activation' },
              },
            } as unknown as PanelProps['props']
          }
          session={{
            device: sessionDevice.id,
            observation: 'obs',
            login: row.login,
          }}
          openEquipment={() => {}}
          active={active}
        />
      </ScreenVisibility.Provider>
    </NavigationControlsContext.Provider>
  );
}

it('keeps a hidden session on its own tab while another session changes tabs', async () => {
  const view = render(<Panel active tab="information" />);
  await waitForSessionReady();
  view.rerender(<Panel active={false} tab="information" />);
  await act(async () => {});
  vi.mocked(pppoeAPI.history).mockClear();
  vi.mocked(radioAPI.link).mockClear();
  vi.mocked(radioAPI.enlace).mockClear();

  for (const tab of ['history', 'link', 'information'] as const) {
    view.rerender(<Panel active={false} tab={tab} />);
    await act(async () => {});
    expect(
      screen.getByRole('tab', { name: 'Resumo', hidden: true }),
    ).toHaveAttribute('aria-selected', 'true');
  }

  expect(pppoeAPI.history).not.toHaveBeenCalled();
  expect(radioAPI.link).not.toHaveBeenCalled();
  expect(radioAPI.enlace).not.toHaveBeenCalled();
});

it('keeps one live read open while the tab changes', async () => {
  const running = sessionPP({
    total: 0,
    job: { id: 'open-read', state: 'RUNNING', code: 'OK' },
  });
  vi.mocked(pppoeReadAPI.start).mockResolvedValue(running);
  vi.mocked(pppoeReadAPI.status).mockResolvedValue(running);
  const view = render(<Panel active tab="information" />);
  await waitForSessionReady();
  await act(async () => {});
  expect(pppoeReadAPI.start).toHaveBeenCalledTimes(1);

  for (const tab of ['history', 'link', 'information'] as const) {
    view.rerender(<Panel active tab={tab} />);
    await act(async () => {});
  }

  expect(pppoeReadAPI.start).toHaveBeenCalledTimes(1);
  expect(pppoeReadAPI.cancel).not.toHaveBeenCalled();
});
