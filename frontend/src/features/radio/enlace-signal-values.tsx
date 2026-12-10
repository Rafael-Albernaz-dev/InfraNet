import type { EnlaceView, RadioLink } from '../equipment/radio-api';
import { sessionSignalLabel } from '../equipment/ap-station-signal-label';

export function enlaceSignalPair(view?: EnlaceView, link?: RadioLink) {
  const {
    station: observed,
    choices,
    station_signal: saved,
    live_station_signal: live,
    state,
  } = view ?? {};
  const station = link ?? observed;
  const ap = link?.ap_id ?? choices?.[0]?.ap_id;
  if (!station || !ap) return '—';
  const row = {
    ap_station: {
      ap_id: ap,
      interface: station.interface,
      bssid: station.bssid,
      mac: station.mac,
    },
    ap_signal: saved,
    state: state === 'offline' ? 'OFFLINE' : undefined,
  };
  const tx = sessionSignalLabel(row, 'signal_cpe', live);
  const rx = sessionSignalLabel(row, 'signal_ap', live);
  return (
    <>
      <span title={tx.title}>{tx.text.replace(' dBm', '')}</span>
      {' / '}
      <span title={rx.title}>{rx.text.replace(' dBm', '')}</span>
      {(tx.text !== '—' || rx.text !== '—') && ' dBm'}
    </>
  );
}
