import { useEffect, useState } from 'react';
import type {
  MonitoringBucketPoint,
  MonitoringSeriesKind,
} from '../../platform/wails/monitoring';
import { pppoeAPI, pppoeReadAPI } from '../../platform/wails/pppoe';
import type {
  PPReadResult,
  PPReadRow,
} from '../../platform/wails/presentation';
import { radioAPI } from '../../platform/wails/radio';
import type { RadioReading } from '../equipment/radio-api';
import { RadioModes } from '../equipment/radio-contract';

type SnapshotRow = PPReadRow & {
  concentrator?: { fields?: Record<string, string | undefined> };
};

const LIVE_CADENCE_MS = 2000;
const JOB_POLL_MS = 250;
const MAX_POLL_STEPS = 20;

export type LiveSampleInput = {
  enabled: boolean;
  doc?: Document;
  profile: string;
  activation: string;
  deviceId: string;
  revision: number;
  kind: MonitoringSeriesKind;
  iface?: string;
};

function sleep(ms: number): Promise<void> {
  return new Promise((resolve) => setTimeout(resolve, ms));
}

function opId(kind: string, seq: number): string {
  return `mon-rt-${kind}-${Date.now()}-${seq}`;
}

function parseNum(raw?: string): number | undefined {
  if (!raw) return undefined;
  const n = Number(raw.trim().replace(/[^0-9.-]/g, ''));
  return Number.isFinite(n) ? n : undefined;
}

function singlePoint(v?: number): MonitoringBucketPoint | null {
  if (v == null) return null;
  const at = Math.floor(Date.now() / 1000);
  return { at, min: v, avg: v, max: v, samples: 1 };
}

function sensorMap(read: PPReadResult): Map<string, string> {
  const map = new Map<string, string>();
  for (const r of (read.rows || []) as SnapshotRow[]) {
    const fields = r.kind === 'health-v7' ? r.concentrator?.fields : undefined;
    if (fields?.name) map.set(fields.name, fields.value || '');
  }
  return map;
}

function memPct(
  summary?: Record<string, string | undefined>,
): number | undefined {
  const free = parseNum(summary?.['free-memory']);
  const total = parseNum(summary?.['total-memory']);
  if (free == null || total == null || total <= 0) return undefined;
  return ((total - free) * 100) / total;
}

function extractConcSummaryPoint(
  kind: MonitoringSeriesKind,
  read?: PPReadResult,
): MonitoringBucketPoint | null {
  const rows = (read?.rows || []) as SnapshotRow[];
  if (!rows.length) return null;
  const summary = rows.find((r) => r.kind === 'summary')?.concentrator?.fields;
  if (kind === 'cpu') return singlePoint(parseNum(summary?.cpu));
  if (kind === 'mem') return singlePoint(memPct(summary));
  if (kind === 'temp' || kind === 'volt') {
    const key = kind === 'temp' ? 'temperature' : 'voltage';
    return singlePoint(parseNum(sensorMap(read!).get(key)));
  }
  return singlePoint(parseNum(summary?.latency));
}

function toMbps(bps?: number): number | undefined {
  return bps == null ? undefined : bps / 1_000_000;
}

function extractInterfacePoint(
  read?: PPReadResult,
  iface?: string,
): MonitoringBucketPoint | null {
  const uplinks = (read?.rows || []).filter((r) => r.kind === 'uplink');
  const row = (iface && uplinks.find((r) => r.name === iface)) || uplinks[0];
  if (!row) return null;
  const rx = toMbps(row.download?.max ?? row.rx?.max);
  const tx = toMbps(row.upload?.max ?? row.tx?.max);
  if (rx == null && tx == null) return null;
  return {
    at: Math.floor(Date.now() / 1000),
    min: rx,
    avg: rx,
    max: rx,
    avg2: tx,
    samples: 1,
  };
}

function extractRadioPoint(
  kind: MonitoringSeriesKind,
  reading?: RadioReading,
): MonitoringBucketPoint | null {
  if (!reading) return null;
  const at = Math.floor(Date.now() / 1000);
  const clients = reading.clients || [];
  if (kind === 'ap_clients') return singlePoint(clients.length);
  const signals: number[] = [];
  const mods: number[] = [];
  for (const c of clients) {
    for (const m of c.metrics || []) {
      if (m.name === 'signal') signals.push(m.value);
      if (m.name === 'tx_rate') mods.push(m.value);
    }
  }
  if (kind === 'ap_signal') {
    if (!signals.length) return null;
    const avg = signals.reduce((a, b) => a + b, 0) / signals.length;
    const noise = (reading.interfaces || [])
      .flatMap((i) => i.metrics || [])
      .find((m) => m.name === 'noise')?.value;
    return {
      at,
      min: Math.min(...signals),
      avg,
      max: Math.max(...signals),
      avg2: noise,
      samples: 1,
    };
  }
  if (!mods.length) return null;
  const cap = (mods.reduce((a, b) => a + b, 0) / mods.length) * 0.62;
  return { at, min: 0, avg: 0, max: 0, avg2: cap, samples: 1 };
}

async function waitJob<T>(
  poll: () => Promise<{ state?: string; value?: T }>,
  cancel: () => void,
  aborted: () => boolean,
): Promise<T | undefined> {
  for (let step = 0; step < MAX_POLL_STEPS; step++) {
    if (aborted()) {
      cancel();
      return undefined;
    }
    const res = await poll();
    if (res.state === 'SUCCEEDED') return res.value;
    if (res.state && res.state !== 'RUNNING') return undefined;
    await sleep(JOB_POLL_MS);
  }
  cancel();
  return undefined;
}

async function pollReadJob(
  input: LiveSampleInput,
  scope: string,
  seq: number,
  aborted: () => boolean,
): Promise<PPReadResult | undefined> {
  const start = await pppoeReadAPI.start(
    input.profile,
    input.activation,
    input.deviceId,
    opId(scope, seq),
    scope,
    '',
    [],
    input.revision,
  );
  const jobId = start.data?.job?.id;
  if (start.code !== 'OK' || !jobId) return start.data?.read;
  return waitJob(
    async () => {
      const st = await pppoeReadAPI.status(
        input.profile,
        input.activation,
        jobId,
      );
      return { state: st.data?.job?.state, value: st.data?.read };
    },
    () => {
      void pppoeReadAPI.cancel(input.profile, input.activation, jobId);
    },
    aborted,
  );
}

async function pollSessionCount(
  input: LiveSampleInput,
  seq: number,
  aborted: () => boolean,
): Promise<MonitoringBucketPoint | null> {
  const start = await pppoeAPI.start(
    input.profile,
    input.activation,
    input.deviceId,
    opId('sess', seq),
    input.revision,
  );
  const jobId = start.data?.job?.id;
  if (start.code !== 'OK' || !jobId) return null;
  const count = await waitJob(
    async () => {
      const st = await pppoeAPI.status(input.profile, input.activation, jobId);
      return {
        state: st.data?.job?.state,
        value: st.data?.current?.online ?? st.data?.total,
      };
    },
    () => {
      void pppoeAPI.cancel(input.profile, input.activation, jobId);
    },
    aborted,
  );
  return singlePoint(count);
}

async function pollRadioReading(
  input: LiveSampleInput,
  seq: number,
  aborted: () => boolean,
): Promise<MonitoringBucketPoint | null> {
  const start = await radioAPI.start(input.profile, input.activation, {
    device_id: input.deviceId,
    revision: input.revision,
    operation_id: opId('radio', seq),
    mode: RadioModes.once,
  });
  const jobId = start.data?.job?.id;
  if (start.code !== 'OK' || !jobId) {
    return extractRadioPoint(input.kind, start.data?.reading);
  }
  const reading = await waitJob(
    async () => {
      const st = await radioAPI.status(input.profile, input.activation, jobId);
      return { state: st.data?.job?.state, value: st.data?.reading };
    },
    () => {
      void radioAPI.cancel(input.profile, input.activation, jobId);
    },
    aborted,
  );
  return extractRadioPoint(input.kind, reading);
}

async function readOneLiveSample(
  input: LiveSampleInput,
  seq: number,
  aborted: () => boolean,
): Promise<MonitoringBucketPoint | null> {
  if (
    input.kind === 'cpu' ||
    input.kind === 'mem' ||
    input.kind === 'temp' ||
    input.kind === 'volt' ||
    input.kind === 'latency'
  ) {
    const read = await pollReadJob(input, 'conc-summary', seq, aborted);
    return extractConcSummaryPoint(input.kind, read);
  }
  if (
    input.kind === 'traffic' ||
    input.kind === 'interface' ||
    input.kind === 'ap_traffic'
  ) {
    const read = await pollReadJob(input, 'health', seq, aborted);
    return extractInterfacePoint(read, input.iface);
  }
  if (input.kind === 'sessions') {
    return pollSessionCount(input, seq, aborted);
  }
  return pollRadioReading(input, seq, aborted);
}

/**
 * Runs a single live read job at <=2s cadence while the chart is in "Ao vivo"
 * and visible, using existing device read scopes and cancelling on exit.
 */
export function useMonitoringLiveSample(
  input: LiveSampleInput,
): MonitoringBucketPoint[] {
  const scopeKey = `${input.profile}|${input.activation}|${input.deviceId}|${input.kind}|${input.iface || ''}`;
  const [state, setState] = useState<{
    key: string;
    points: MonitoringBucketPoint[];
  }>({ key: scopeKey, points: [] });
  const { enabled, doc, profile, activation, deviceId, revision, kind, iface } =
    input;

  useEffect(() => {
    if (!enabled || !profile || !deviceId) return;
    let dead = false;
    let seq = 0;
    const isVisible = () => !doc || doc.visibilityState !== 'hidden';
    const loop = async () => {
      while (!dead) {
        if (isVisible()) {
          seq += 1;
          const pt = await readOneLiveSample(
            {
              enabled,
              doc,
              profile,
              activation,
              deviceId,
              revision,
              kind,
              iface,
            },
            seq,
            () => dead || !isVisible(),
          ).catch(() => null);
          if (!dead && pt) {
            setState((prev) => ({
              key: scopeKey,
              points: [
                ...(prev.key === scopeKey ? prev.points.slice(-59) : []),
                pt,
              ],
            }));
          }
        }
        await sleep(LIVE_CADENCE_MS);
      }
    };
    void loop();
    return () => {
      dead = true;
    };
  }, [
    enabled,
    doc,
    profile,
    activation,
    deviceId,
    revision,
    kind,
    iface,
    scopeKey,
  ]);

  return enabled && state.key === scopeKey ? state.points : [];
}
