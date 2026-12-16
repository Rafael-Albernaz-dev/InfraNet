import { act, render, screen } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import { formatPPUptime } from '../../features/equipment/pppoe-format';
import { pppValue } from '../../features/pppoe/ppp-columns';
import { PPReadBandwidthTable } from '../../features/pppoe/pppoe-read-views';
import { SessionCoreBlock } from '../../features/pppoe/pppoe-session-summary-blocks';
import { SessionHeader } from '../../features/pppoe/pppoe-session-header';
import { RadioClientRow } from '../../features/radio/radio-client-row';
import type { Device } from '../../features/equipment/equipment-api';
import { RadioTransports } from '../../features/equipment/radio-contract';
import type { PPObservation, PPRow } from '../../platform/wails/pppoe-types';

const ROUTEROS_RAW = '1w2d03:04:05';
// 1w + 2d + 3h + 4m + 5s = 788645 s
const UPTIME_NS = 788645 * 1e9;
const UPTIME_INTERVAL = { known: true, min: UPTIME_NS, max: UPTIME_NS };

const device = {
  id: 'conc-1',
  name: 'CCR-Borda',
  address: '192.0.2.1',
  port: 22,
  transport: RadioTransports.ssh,
  active: true,
  revision: 1,
} as unknown as Device;

const row = {
  row_id: 'row-1',
  login: 'cliente.demo',
  client: 'Cliente Demo',
  state: 'ONLINE',
  address: '198.51.100.10',
  uptime: UPTIME_INTERVAL,
  duplicates: 1,
  caller_id: '02:00:00:00:00:01',
  session_id: '81000001',
} as unknown as PPRow;

const observation = {
  observation_id: 'obs-1',
  provenance: { ended_at: '2026-11-30T12:00:00Z' },
} as unknown as PPObservation;

describe('readable connected uptime across all screens', () => {
  it('uses two adjacent units in cells and three in the session header', () => {
    const expected = formatPPUptime(UPTIME_INTERVAL);
    expect(expected).toBe('9 d 3 h');
    expect(formatPPUptime(ROUTEROS_RAW)).toBe(expected);

    // 1. PPP sessions list column
    const listText = pppValue(
      { kind: 'session', name: 'cliente.demo', session: row } as never,
      'uptime',
    );
    expect(listText).toBe(expected);

    // 2. Bandwidth / read views table
    const readView = render(
      <PPReadBandwidthTable
        rows={[
          {
            row_id: 'row-1',
            login: 'cliente.demo',
            uptime: UPTIME_INTERVAL,
          } as never,
        ]}
        calculated={false}
        sampleAge={0}
      />,
    );
    expect(screen.getByText(expected)).toBeVisible();
    expect(screen.queryByText(ROUTEROS_RAW)).toBeNull();
    readView.unmount();

    // 3. Session summary block
    const summaryView = render(
      <SessionCoreBlock selected={row} current={observation} device={device} />,
    );
    expect(screen.getByText(expected)).toBeVisible();
    summaryView.unmount();

    // 4. Session header
    const headerView = render(
      <SessionHeader
        selected={row}
        current={observation}
        device={device}
        profile="p1"
        activation="a1"
        disabled={false}
        detailTab="information"
        setDetailTab={() => {}}
        detailHeadingRef={{ current: null }}
        detailIntentRef={{ current: 0 }}
        detailTriggerRef={{ current: null }}
        select={() => {}}
        back={() => {}}
      />,
    );
    expect(screen.getByText(/conectado há 9 d 3 h 4 min/)).toBeVisible();
    headerView.unmount();

    // 5. AP > Clients table row
    render(
      <table>
        <tbody>
          <RadioClientRow
            client={{
              mac: '02:00:00:00:00:01',
              name: 'Cliente Demo',
              interface: 'wlan1',
              bssid: '02:00:00:00:00:ff',
              login: 'cliente.demo',
              wireless_uptime: ROUTEROS_RAW,
              metrics: [],
            }}
            name="cliente.demo"
          />
        </tbody>
      </table>,
    );
    expect(screen.getByText(expected)).toBeVisible();
    expect(screen.queryByText(ROUTEROS_RAW)).toBeNull();
  });
});

it('advances the live session header without skipping a zero minute', () => {
  vi.useFakeTimers();
  const min = 10825 * 1e9;
  try {
    const header = render(
      <SessionHeader
        {...({
          selected: { ...row, uptime: { known: true, min, max: min } },
          current: observation,
          device,
          detailHeadingRef: { current: null },
        } as React.ComponentProps<typeof SessionHeader>)}
      />,
    );
    expect(screen.getByText(/conectado há 3 h 0 min 25 s/)).toBeVisible();
    act(() => vi.advanceTimersByTime(1000));
    expect(screen.getByText(/conectado há 3 h 0 min 26 s/)).toBeVisible();
    header.unmount();
  } finally {
    vi.useRealTimers();
  }
});
