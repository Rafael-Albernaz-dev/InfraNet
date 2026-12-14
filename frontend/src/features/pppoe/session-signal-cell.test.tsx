import { render, screen } from '@testing-library/react';
import { expect, it } from 'vitest';
import { sessionSignalCell } from './session-signal-table-cell';
import { sessionSignalLabel } from '../equipment/ap-station-signal-label';
import type { PPRow } from '../../platform/wails/pppoe-types';

const at = new Date().toISOString();
const station = {
  ap_id: 'synthetic-ap',
  mac: '02:00:5E:00:00:01',
  interface: 'wlan1',
  bssid: '02:00:5E:00:00:02',
};
const row: PPRow = {
  row_id: 'row',
  remote_id: '',
  session_id: '',
  login: 'synthetic',
  address: '',
  caller_id: station.mac,
  uptime: { known: false, min: 0, max: 0 },
  duplicates: 1,
  ap_station: station,
  ap_signal: { at, seen: true, rx: -65, tx: -57 },
};

function show(sample: PPRow) {
  render(
    <table>
      <tbody>
        <tr>
          {sessionSignalCell(sample, 'signal_ap')}
          {sessionSignalCell(sample, 'signal_cpe')}
        </tr>
      </tbody>
    </table>,
  );
}

it('shows RX received by the AP and TX received by the CPE', () => {
  show(row);
  expect(screen.getAllByRole('cell').map((cell) => cell.textContent)).toEqual([
    '-65 dBm',
    '-57 dBm',
  ]);
});

it('explains missing TX while keeping the RX reading', () => {
  show({ ...row, ap_signal: { at, seen: true, rx: -65 } });
  expect(screen.getByText('-65 dBm')).toBeVisible();
  expect(screen.getByText('—')).toHaveAttribute(
    'title',
    'O AP não informa o sinal desta CPE',
  );
});

it('keeps the link when the station has left Registration', () => {
  show({ ...row, ap_signal: { at, seen: false } });
  for (const cell of screen.getAllByText('—'))
    expect(cell).toHaveAttribute('title', 'O AP não vê este cliente agora');
});

it('shows a muted dash with a link explanation for each signal', () => {
  show({ ...row, ap_station: undefined, state: 'OFFLINE' });
  const missing = screen.getAllByTitle('CPE não vinculada');
  expect(missing).toHaveLength(2);
  for (const cell of missing) {
    expect(cell).toHaveTextContent('—');
    expect(cell).toHaveClass('muted');
  }
});

it('hides both old signals while a linked session is offline', () => {
  show({ ...row, state: 'OFFLINE' });
  for (const cell of screen.getAllByText('—'))
    expect(cell).toHaveAttribute('title', 'Sessão desconectada');
});

it('keeps a good signal only until 30 seconds after a failed AP read', () => {
  const error = { code: 'AP_REGISTRATION_UNREACHABLE', seen: false };
  const start = Date.parse(at);
  expect(sessionSignalLabel(row, 'signal_ap', error, start + 29_999)).toEqual({
    text: '-65 dBm',
    title: 'O AP não respondeu · última leitura há 29 s',
  });
  expect(sessionSignalLabel(row, 'signal_ap', error, start + 30_000)).toEqual({
    text: '—',
    title: 'O AP não respondeu',
  });
  expect(
    sessionSignalLabel(
      row,
      'signal_ap',
      { ...error, code: 'TRUST_CHANGED' },
      start + 1,
    ),
  ).toEqual({
    text: '—',
    title: 'A chave SSH do AP mudou',
  });
});
