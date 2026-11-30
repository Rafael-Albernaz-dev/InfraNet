export const formatter = (digits = 0, minimum = 0) =>
  new Intl.NumberFormat('pt-BR', {
    maximumFractionDigits: digits,
    minimumFractionDigits: minimum,
  });
export const digits = (n: number) => {
  if (n < 10) return 2;
  if (n < 100) return 1;
  return 0;
};

export function routerDurationSeconds(raw?: string): number | undefined {
  if (!raw) return;
  const value = raw.replace(/\s+/g, '');
  let seconds = 0;
  const units: Record<string, number> = {
    w: 604800,
    d: 86400,
    h: 3600,
    min: 60,
    m: 60,
    s: 1,
    ms: 0.001,
  };
  const matches = [...value.matchAll(/(\d+(?:\.\d+)?)(min|ms|w|d|h|m|s)/g)];
  if (!matches.length || matches.map((m) => m[0]).join('') !== value) {
    const clock =
      /^(?:(\d+)w)?(?:(\d+)d)?(\d+):(\d{2}):(\d{2}(?:\.\d+)?)$/.exec(value);
    return clock && Number(clock[4]) < 60 && Number(clock[5]) < 60
      ? Number(clock[1] || 0) * 604800 +
          Number(clock[2] || 0) * 86400 +
          Number(clock[3]) * 3600 +
          Number(clock[4]) * 60 +
          Number(clock[5])
      : undefined;
  }
  for (const m of matches) seconds += Number(m[1]) * units[m[2]];
  return seconds;
}

export function formatDayClock(seconds: number) {
  const whole = Math.floor(seconds);
  const days = Math.floor(whole / 86400);
  const clock = [
    Math.floor(whole / 3600) % 24,
    Math.floor(whole / 60) % 60,
    whole % 60,
  ]
    .map((part) => String(part).padStart(2, '0'))
    .join(':');
  return days ? `${formatter().format(days)} d ${clock}` : clock;
}
