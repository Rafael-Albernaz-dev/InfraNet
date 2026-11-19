import type { PPReadRow } from '../../platform/wails/presentation';
import type { Device } from './equipment-api';
import {
  formatDate,
  formatDuration,
  formatRouterDuration,
  uptimeTitle,
} from './network-format';
export const id = () => crypto.randomUUID();

export const readingAge = (at?: string, now = Date.now()) =>
  at && Number.isFinite(Date.parse(at)) && Date.parse(at) <= now
    ? `há ${formatDuration((now - Date.parse(at)) / 1000)}`
    : '';
export function formatClock(at?: string): string {
  if (!at) return '';
  const ms = Date.parse(at);
  if (!Number.isFinite(ms)) return '';
  const d = new Date(ms);
  return `${String(d.getHours()).padStart(2, '0')}:${String(d.getMinutes()).padStart(2, '0')}`;
}
export const stamp = (d: Device) => readingAge(d.result?.observed_at);

export function liveReading(d: Device, now = Date.now()) {
  const at = Date.parse(d.live?.at || '');
  return Number.isFinite(at) &&
    now - at <= 180_000 &&
    d.live?.cpu !== undefined &&
    d.live?.uptime_seconds !== undefined
    ? d.live
    : undefined;
}

export function latestSavedReading(d: Device, now = Date.now()) {
  const saved = savedReading(d);
  const live = liveReading(d, now);
  if (!live) return saved;
  const uptime = formatDuration(live.uptime_seconds!);
  return { ...saved, at: live.at!, cpu: live.cpu, uptime, exactUptime: uptime };
}

function savedReading(d: Device) {
  const radioAt = Date.parse(d.radio_summary?.observed_at || '');
  const monitorAt = Date.parse(d.monitoring_at || ''),
    summaryAt = Date.parse(d.result?.observed_at || '');
  if (
    d.radio_summary &&
    Number.isFinite(radioAt) &&
    (!Number.isFinite(monitorAt) || radioAt >= monitorAt) &&
    (!Number.isFinite(summaryAt) || radioAt >= summaryAt)
  )
    return {
      at: d.radio_summary.observed_at,
      version: d.radio_summary.version,
      cpu: d.radio_summary.cpu,
      uptime: formatRouterDuration(d.radio_summary.uptime),
      exactUptime: d.radio_summary.uptime,
    };
  if (
    d.monitoring &&
    Number.isFinite(monitorAt) &&
    (!Number.isFinite(summaryAt) || monitorAt >= summaryAt)
  )
    return {
      at: d.monitoring_at!,
      version: d.monitoring.version,
      cpu: d.monitoring.cpu,
      uptime: d.monitoring.uptime.known
        ? formatDuration(d.monitoring.uptime.min / 1e9)
        : 'Não informado nesta leitura',
      exactUptime: uptimeTitle(d.monitoring.uptime),
    };
  return {
    at: d.result?.observed_at || '',
    version: d.result?.version,
    cpu: d.result?.cpu_percent,
    uptime: formatRouterDuration(d.result?.uptime),
    exactUptime: d.result?.uptime,
  };
}

export function formatRestarts(row?: PPReadRow) {
  return (
    `Reinícios 7 d: ${row?.used ?? 'Não informado nesta leitura'} · 30 d: ${row?.size ?? 'Não informado nesta leitura'}. ` +
    'Detectados entre leituras; reinícios múltiplos no mesmo intervalo contam como um.'
  );
}

export function equipmentPulseState(device: Device, now = Date.now()) {
  const at = device.pulse?.checked_at;
  if (!device.active || !at) return '';
  const age = (now - Date.parse(at)) / 1000;
  const fresh = device.cpe_login ? age >= 0 && age < 24 * 60 * 60 : age <= 90;
  return Number.isFinite(age) && fresh ? device.pulse?.state || '' : '';
}

export function routerDurationSeconds(value?: string): number | undefined {
  if (!value) return;
  const clean = value.replace(/\s+/g, '');
  const units: Record<string, number> = {
    w: 604800,
    d: 86400,
    h: 3600,
    m: 60,
    s: 1,
    ms: 0.001,
  };
  const matches = [...clean.matchAll(/(\d+(?:\.\d+)?)(ms|w|d|h|m|s)/g)];
  if (!matches.length || matches.map((m) => m[0]).join('') !== clean) {
    const clock =
      /^(?:(\d+)w)?(?:(\d+)d)?(\d+):(\d{2}):(\d{2}(?:\.\d+)?)$/.exec(clean);
    if (!clock || Number(clock[4]) >= 60 || Number(clock[5]) >= 60) return;
    return (
      Number(clock[1] || 0) * 604800 +
      Number(clock[2] || 0) * 86400 +
      Number(clock[3]) * 3600 +
      Number(clock[4]) * 60 +
      Number(clock[5])
    );
  }
  return matches.reduce((sum, m) => sum + Number(m[1]) * units[m[2]], 0);
}

type UptimeSample = { seconds: number; at: number };

function latestUptimeSample(
  device: Device,
  now: number,
): UptimeSample | undefined {
  const candidates: UptimeSample[] = [];
  const push = (seconds: number | undefined, iso?: string) => {
    if (seconds === undefined || !Number.isFinite(seconds) || seconds < 0)
      return;
    const at = Date.parse(iso || '');
    candidates.push({ seconds, at: Number.isFinite(at) ? at : now });
  };
  const live = liveReading(device, now);
  if (live) push(live.uptime_seconds, live.at);
  if (device.monitoring?.uptime?.known)
    push(device.monitoring.uptime.min / 1e9, device.monitoring_at);
  push(
    routerDurationSeconds(device.result?.uptime),
    device.result?.observed_at,
  );
  push(
    routerDurationSeconds(device.radio_summary?.uptime),
    device.radio_summary?.observed_at,
  );
  candidates.sort((a, b) => b.at - a.at);
  return candidates[0];
}

export function formatLastReboot(
  device: Device,
  fallback = 'Não informado nesta leitura',
  now = Date.now(),
): string {
  if (device.last_reboot && Number.isFinite(Date.parse(device.last_reboot)))
    return formatDate(device.last_reboot);
  const sample = latestUptimeSample(device, now);
  if (!sample) return fallback;
  const bootMs = sample.at - sample.seconds * 1000;
  if (!Number.isFinite(bootMs) || bootMs <= 0) return fallback;
  return `${formatDate(new Date(bootMs).toISOString(), true)} (calculado pelo tempo ligado)`;
}
