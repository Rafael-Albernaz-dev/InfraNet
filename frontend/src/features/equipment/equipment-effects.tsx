import { useJobCompletionSyncEffect } from './equipment-completion-sync';
import { useEffect, useRef } from 'react';
import type { Device, Job } from './equipment-api';
import { equipmentAPI as api, equipmentMessage } from './equipment-api';
import { clearPendingStartsForJob } from './equipment-pending-revisions';
import { isTransientRead } from '../../shared/read-retry';
import { useScreenRead } from '../../shared/hooks/use-screen-read';
import { useLatestRef } from '../../shared/hooks/use-latest-ref';
export { useDeviceListEffect } from './inventory-list-effect';
type UseJobPollEffectProps = {
  job?: Job;
  profile: string;
  activation: string;
  surfaceRef: React.MutableRefObject<number>;
  setError: (v: string) => void;
  setJob: (v: Job | undefined) => void;
  reload: React.Dispatch<React.SetStateAction<number>>;
};
export function useJobPollEffect(p: UseJobPollEffectProps) {
  const latestRef = useLatestRef(p);
  useEffect(() => {
    const p = latestRef.current;

    if (!p.job || p.job.state !== 'RUNNING') return;
    const jobId = p.job.id;
    let stopped = false;
    let timer: ReturnType<typeof setTimeout>;
    let failures = 0;
    const intent = p.surfaceRef.current;
    const failed = (code: string) => {
      if (intent === p.surfaceRef.current)
        p.setError(
          equipmentMessage(code) +
            ' Estado da consulta ainda não confirmado; retome pelo mesmo botão, sem nova autenticação automática.',
        );
      if (++failures < 3) timer = setTimeout(() => void poll(), 250);
      else p.setJob(undefined);
    };
    const poll = async () => {
      try {
        const r = await api.status(p.profile, p.activation, jobId);
        if (stopped) return;
        if (r.code !== 'OK' || !r.data?.job) return failed(r.code);
        const current = r.data.job;
        if (failures && intent === p.surfaceRef.current) p.setError('');
        failures = 0;
        if (current.state !== 'RUNNING') {
          clearPendingStartsForJob(p.profile, p.activation, current);
          p.setJob(intent === p.surfaceRef.current ? current : undefined);
          if (current.code !== 'OK' && intent === p.surfaceRef.current)
            p.setError(equipmentMessage(current.code));
          if (current.kind === 'device.query-start') p.reload((n) => n + 1);
        } else {
          timer = setTimeout(() => void poll(), 250);
        }
      } catch {
        if (!stopped) failed('SERVICE_UNAVAILABLE');
      }
    };
    timer = setTimeout(() => void poll(), 150);
    return () => {
      stopped = true;
      clearTimeout(timer);
    };
  }, [
    latestRef,
    p.job,
    p.profile,
    p.activation,
    p.surfaceRef,
    p.setError,
    p.setJob,
    p.reload,
  ]);
}

type UseDetailDeviceSyncEffectsProps = {
  targetID?: string;
  workspaceOwned?: boolean;
  doc?: Document;
  profile: string;
  activation: string;
  connected: boolean;
  detailOpen: boolean;
  selected?: Device;
  job?: Job;
  onSelect?: (id: string) => void;
  detailReadRef: React.MutableRefObject<number>;
  surfaceRef: React.MutableRefObject<number>;
  setSelected: (d: Device | undefined) => void;
  setDetailOpen: (v: boolean) => void;
  setError: (v: string) => void;
};
export function useDetailDeviceSyncEffects(p: UseDetailDeviceSyncEffectsProps) {
  const { detailReadRef } = p;
  const requested =
    p.targetID ||
    (!p.workspaceOwned && p.detailOpen ? p.selected?.id : undefined);
  const completed = useRef('');
  const revision =
    p.targetID || p.workspaceOwned ? undefined : p.selected?.revision;
  const scope = JSON.stringify([p.profile, p.activation, requested, revision]);
  useEffect(() => {
    if (!requested) completed.current = '';
  }, [requested]);
  useJobCompletionSyncEffect(p);
  return useScreenRead({
    doc: p.doc,
    enabled: Boolean(requested && p.connected),
    scope,
    cadence: p.workspaceOwned ? 5000 : 0,
    retryAfterTimeout: true,
    read: async (current) => {
      if (!requested || (!p.workspaceOwned && completed.current === scope))
        return;
      const read = ++detailReadRef.current;
      const intent = p.surfaceRef.current;
      const owns = () =>
        current() &&
        intent === p.surfaceRef.current &&
        read === detailReadRef.current;
      const result = await api
        .get(p.profile, p.activation, requested)
        .catch(() => undefined);
      if (!owns()) return;
      if (isTransientRead(result?.code)) return 'retry';
      completed.current = scope;
      if (result?.code === 'OK' && result.data?.device?.id === requested) {
        p.setSelected(result.data.device);
        p.setDetailOpen(true);
      } else {
        p.setError(
          equipmentMessage(
            result?.code === 'OK'
              ? 'REVISION_CONFLICT'
              : result?.code || 'SERVICE_UNAVAILABLE',
          ),
        );
      }
    },
  });
}
