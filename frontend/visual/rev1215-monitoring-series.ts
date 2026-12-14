import type {
  MonitoringBucketPoint,
  MonitoringSeriesData,
  MonitoringSeriesInput,
} from '../src/platform/wails/monitoring';
import samples from './rev1215-monitoring-samples.json';

const markers = [
  {
    before: 120,
    kind: 'POWER_REBOOT',
    label: 'Reinício',
    detail: 'Reinício · energia (tensão caiu para 21,8 V)',
  },
  {
    before: 12_000,
    kind: 'CONFIG_CHANGE',
    label: 'Configuração',
    detail: 'Mudança de configuração · /queue simple',
  },
  {
    before: 108_000,
    kind: 'OFFLINE',
    label: 'Sem resposta',
    detail: 'Sem resposta ao ping · 6 min',
  },
  {
    before: 352_800,
    kind: 'REBOOT',
    label: 'Reinício',
    detail: 'Reinício · firmware 7.14.2 → 7.14.3',
  },
];

function captureSample(
  scene: string | undefined,
  input: MonitoringSeriesInput,
) {
  if (
    scene === 'r1215-11-sessoes-marcas-7-dias' &&
    input.kind === 'sessions' &&
    input.window === '7d'
  )
    return samples.sessoes;
  if (scene !== 'r1215-10-saude-2x2' || input.window !== '24h') return;
  const health = {
    cpu: samples.cpu,
    mem: samples.mem,
    temp: samples.temp,
    volt: samples.volt,
  };
  if (Object.hasOwn(health, input.kind))
    return health[input.kind as keyof typeof health];
}

function pointsFor(
  sample: typeof samples.cpu,
  kind: string,
): MonitoringBucketPoint[] {
  const [primary, secondary] = sample.values;
  return primary.map((avg, i) => {
    const at = sample.start + i * sample.step;
    if (avg == null) return { at, gap: true, samples: 0 };
    const next = secondary?.[i] ?? avg;
    return {
      at,
      avg,
      samples: 1,
      min: Math.min(avg, next),
      max: Math.max(avg, next),
      drop: kind === 'sessions' && i === primary.length - 61,
    };
  });
}

function statsFor(history: MonitoringBucketPoint[]) {
  const read = history.filter((p) => p.samples > 0);
  const values = read.map((p) => p.avg ?? 0).sort((a, b) => a - b);
  return {
    now: read.at(-1)?.avg,
    avg: values.reduce((total, value) => total + value, 0) / values.length,
    p95: values[Math.ceil(values.length * 0.95) - 1],
    min: Math.min(...read.map((p) => p.min ?? 0)),
    max: Math.max(...read.map((p) => p.max ?? 0)),
    gaps: 1,
  };
}

export function rev1215MonitoringSeries(
  scene: string | undefined,
  input: MonitoringSeriesInput,
): MonitoringSeriesData | undefined {
  const sample = captureSample(scene, input);
  if (!sample) return;
  const points = pointsFor(sample, input.kind);
  const end = points.at(-1)?.at ?? 0;
  return {
    device_id: input.device_id,
    kind: input.kind,
    window: input.window,
    step_sec: sample.step,
    points,
    stats: statsFor(points),
    markers: markers
      .filter(({ before }) => end - before >= sample.start)
      .map(({ before, ...marker }) => ({ ...marker, at: end - before })),
    supported: true,
  };
}
