import type { PPReadResult } from '../../platform/wails/presentation';
import { ConcBlock, ConcSummary } from './concentrator-blocks';
import {
  concFields,
  flag,
  value,
  type Column,
  type Fields,
} from './concentrator-fields';
import { useConcentratorTime } from './concentrator-time';

const legacy: readonly Column[] = [
  ['Primary NTP', 'primary-ntp'],
  ['Secondary NTP', 'secondary-ntp'],
  ['Last Update From', 'last-update-from'],
  ['Last Update Before', 'last-update-before'],
  ['Last Adjustment', 'last-adjustment'],
];
const current: readonly Column[] = [
  ['Servers', 'servers'],
  ['Status', 'status'],
  ['Synced Server', 'synced-server'],
  ['Synced Stratum', 'synced-stratum'],
  ['System Offset', 'system-offset'],
  ['Freq Drift', 'freq-drift'],
];

function clockFields(clock: Fields, now: number) {
  const router = Date.parse(clock['router-at'] || '');
  const sampled = Date.parse(clock['sampled-at'] || '');
  if (!Number.isFinite(router) || !Number.isFinite(sampled)) return clock;
  const elapsed = Math.max(0, Math.floor((now - sampled) / 1000)) * 1000;
  // Retain the router's sampled UTC offset when formatting its local time.
  const wall = Date.parse(clock['router-at']!.slice(0, 19) + 'Z');
  const time = new Date(wall + elapsed).toISOString().slice(0, 19);
  const offset = Math.round((router + elapsed - (sampled + elapsed)) / 1000);
  return {
    ...clock,
    date: time.slice(0, 10),
    time: time.slice(11),
    difference: String(offset),
  };
}

function difference(raw?: string) {
  if (raw === undefined) return value();
  const seconds = Number(raw);
  return (
    <span className={Math.abs(seconds) > 60 ? 'st-aviso' : undefined}>
      {seconds} s
    </span>
  );
}

function ntpValue(ntp: Fields, key: string) {
  return value(
    ntp[key],
    Object.hasOwn(ntp, key)
      ? 'Sem valor no cliente NTP'
      : 'Esta versão do RouterOS não informa',
  );
}

export function ConcentratorClock({
  result,
  stale,
}: {
  result: PPReadResult;
  stale?: boolean;
}) {
  const now = useConcentratorTime();
  const clock = concFields(result, 'clock');
  const ntp = concFields(result, 'ntp');
  const ntpColumns = result.remote_version?.startsWith('6.') ? legacy : current;
  return (
    <ConcBlock title="Relógio e NTP" result={result}>
      <ConcSummary
        fields={stale ? clock : clockFields(clock, now)}
        columns={[
          [
            'Hora do roteador',
            (row) => value([row.date, row.time].filter(Boolean).join(' ')),
          ],
          [
            'Diferença para este computador',
            (row) => difference(row.difference),
          ],
          ['Fuso', (row) => value(row['time-zone-name'])],
          [
            'Enabled',
            () =>
              value(flag(ntp.enabled), 'Esta versão do RouterOS não informa'),
          ],
          ['Mode', () => ntpValue(ntp, 'mode')],
          ...ntpColumns.map(([name, field]): Column => [
            name,
            () => ntpValue(ntp, String(field)),
          ]),
        ]}
      />
    </ConcBlock>
  );
}
