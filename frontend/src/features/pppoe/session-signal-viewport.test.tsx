import { act, render, screen, waitFor } from '@testing-library/react';
import { afterEach, expect, it, vi } from 'vitest';
import { radioAPI } from '../../platform/wails/radio';
import {
  SessionSignals,
  sessionStation,
  usePPPSignalViewport,
} from './session-signal-viewport';
import { sessionSignalCell } from './session-signal-table-cell';
import type { PPRow } from '../../platform/wails/pppoe-types';

function row(id: string): PPRow {
  return {
    row_id: id,
    remote_id: '',
    session_id: '',
    login: id,
    address: '',
    caller_id: '',
    uptime: { known: true, min: 0, max: 0 },
    duplicates: 1,
    ap_station: {
      ap_id: id,
      mac: '02:00:5E:00:00:01',
      bssid: '02:00:5E:00:00:02',
      interface: 'wlan1',
    },
    ap_signal: { rx: -70, seen: true, at: new Date().toISOString() },
  };
}

function View() {
  const { tableRef, values } = usePPPSignalViewport(
    { profile: 'p', activation: 'a' },
    true,
  );
  return (
    <SessionSignals.Provider value={values}>
      <table ref={tableRef}>
        <tbody>
          {['first-ap', 'second-ap', 'third-ap'].map(row).map((r) => (
            <tr key={r.row_id} data-ap-station={sessionStation(r)}>
              {sessionSignalCell(r, 'signal_ap')}
            </tr>
          ))}
        </tbody>
      </table>
    </SessionSignals.Provider>
  );
}

afterEach(() => {
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

it('requests the scroll-visible APs and stops polling a row after it leaves the viewport', async () => {
  let notify: IntersectionObserverCallback | undefined;
  const watch = vi.fn();
  vi.stubGlobal(
    'IntersectionObserver',
    class {
      constructor(callback: IntersectionObserverCallback) {
        notify = callback;
      }
      observe = watch;
      unobserve = vi.fn();
      disconnect = vi.fn();
    },
  );
  const levels: Record<string, number> = {
    'first-ap': -65,
    'second-ap': -67,
    'third-ap': -69,
  };
  const requestSignals = vi
    .spyOn(radioAPI, 'apStationSignals')
    .mockImplementation(async (_p, _a, stations) => ({
      code: 'OK',
      profile_id: 'p',
      activation_id: 'a',
      data: {
        total: stations.length,
        more: false,
        next_offset: 0,
        ap_station_signals: stations.map((station) => ({
          at: new Date().toISOString(),
          seen: true,
          rx: levels[station.ap_id],
        })),
      },
    }));
  const view = render(<View />);
  const [first, second, third] = screen.getAllByRole('row');
  await waitFor(() => expect(watch).toHaveBeenCalledTimes(3));
  expect(requestSignals).not.toHaveBeenCalled();
  const update = (entries: [Element, boolean][]) =>
    act(() => {
      notify?.(
        entries.map(
          ([target, isIntersecting]) =>
            ({
              target,
              isIntersecting,
              intersectionRatio: Number(isIntersecting),
            }) as IntersectionObserverEntry,
        ),
        {} as IntersectionObserver,
      );
    });
  update([[first, true]]);
  expect(await screen.findByText('-65 dBm')).toBeVisible();
  expect(second).toHaveTextContent('-70 dBm');
  expect(requestSignals).toHaveBeenLastCalledWith('p', 'a', [
    row('first-ap').ap_station,
  ]);
  update([
    [first, false],
    [second, true],
  ]);
  expect(await screen.findByText('-67 dBm')).toBeVisible();
  expect(first).toHaveTextContent('-65 dBm');
  expect(requestSignals).toHaveBeenLastCalledWith('p', 'a', [
    row('second-ap').ap_station,
  ]);
  update([
    [second, false],
    [third, true],
  ]);
  expect(await screen.findByText('-69 dBm')).toBeVisible();
  update([
    [third, false],
    [first, true],
  ]);
  expect(first).toHaveTextContent('-65 dBm');
  expect(second).toHaveTextContent('-67 dBm');
  view.unmount();
});
