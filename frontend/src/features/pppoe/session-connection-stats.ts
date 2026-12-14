import type { PPSessionHistory } from '../../platform/wails/pppoe-types';

const connectionDayMs = 86_400_000;

export function connectionStats(rows: PPSessionHistory[], now: number) {
  const from = now - 30 * connectionDayMs;
  const counts = [1, 7, 30].map(
    (days) =>
      rows.filter((row) => {
        const ended = Date.parse(row.disconnected_at);
        return (
          row.kind !== 'gap' &&
          ended >= now - days * connectionDayMs &&
          ended <= now
        );
      }).length,
  );
  const causes = new Map<string, number>();
  let longest: { seconds: number; at: string } | undefined;
  rows.forEach((row) => {
    const end = Date.parse(row.disconnected_at);
    if (row.kind === 'gap' || !(end >= from && end <= now)) return;
    if (row.reason && !/^não informado/i.test(row.reason))
      causes.set(row.reason, (causes.get(row.reason) || 0) + 1);
    const seconds = row.outage_seconds;
    if (
      !row.still_out &&
      seconds != null &&
      Number.isFinite(seconds) &&
      seconds >= 0 &&
      seconds > (longest?.seconds ?? -1)
    )
      longest = { seconds, at: row.disconnected_at };
  });
  const cause = Array.from(causes).sort(
    (a, b) => b[1] - a[1] || a[0].localeCompare(b[0]),
  )[0];
  return { counts, longest, cause };
}
