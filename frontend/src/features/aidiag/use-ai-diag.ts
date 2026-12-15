import { useCallback, useEffect, useRef, useState } from 'react';
import {
  aiDiagAPI,
  type AIAskJob,
  type AIBindingInput,
  type AIAskResult,
  type AIHistoryResult,
  type AIStatusResult,
} from '../../platform/wails/aidiag';
import { shareInFlight } from '../../shared/in-flight';
import { getCachedAIJob, setCachedAIJob } from './ai-diag-state';

const HISTORY_POLL_MS = 9_000;
const JOB_POLL_MS = 1_000;

const shareStatus = shareInFlight<AIStatusResult>();
const shareHistory = shareInFlight<AIHistoryResult>();
const shareJobStatus = shareInFlight<AIAskResult>();

function useAIHistory(profile: string, activation: string) {
  const [status, setStatus] = useState<AIStatusResult>();
  const [history, setHistory] = useState<AIHistoryResult>();
  const refresh = useCallback(() => {
    void shareStatus('status', aiDiagAPI.status)
      .then(setStatus)
      .catch(() => setStatus({ code: 'UNAVAILABLE', clis: [] }));
    void shareHistory(`${profile}|${activation}`, () =>
      aiDiagAPI.history(profile, activation),
    )
      .then(setHistory)
      .catch(() => setHistory({ code: 'UNAVAILABLE', items: [] }));
  }, [profile, activation]);

  useEffect(() => {
    const first = setTimeout(refresh, 0);
    const timer = setInterval(refresh, HISTORY_POLL_MS);
    return () => {
      clearTimeout(first);
      clearInterval(timer);
    };
  }, [refresh]);

  return { status, history, refresh };
}

function pendingJob(job?: AIAskJob) {
  return (
    job?.state === 'RUNNING' ||
    (job?.state === 'CANCELLED' && job.history_pending)
  );
}

function useAIJob(key: string, refresh: () => void) {
  const [job, setJobState] = useState<AIAskJob | undefined>(() =>
    getCachedAIJob(key),
  );
  const current = useRef(job);
  const update = useCallback(
    (next: AIAskJob) => {
      current.current = next;
      setJobState(next);
      setCachedAIJob(key, next);
    },
    [key],
  );
  const runningID = pendingJob(job) ? job?.id : undefined;
  useEffect(() => {
    if (!runningID) return;
    let alive = true;
    const poll = async () => {
      const res = await shareJobStatus(runningID, () =>
        aiDiagAPI.askStatus(runningID),
      ).catch(() => undefined);
      if (
        !alive ||
        current.current?.id !== runningID ||
        !pendingJob(current.current) ||
        (current.current.state === 'CANCELLED' &&
          res?.job?.state === 'RUNNING') ||
        res?.code !== 'OK' ||
        !res.job
      )
        return;
      update(res.job);
      if (res.job.state !== 'RUNNING') refresh();
    };
    const first = setTimeout(() => void poll(), 0);
    const timer = setInterval(() => void poll(), JOB_POLL_MS);
    return () => {
      alive = false;
      clearTimeout(first);
      clearInterval(timer);
    };
  }, [runningID, update, refresh]);
  const cancel = async () => {
    const id = current.current?.id;
    if (!id) return;
    const res = await aiDiagAPI.askCancel(id).catch(() => undefined);
    if (res?.code === 'OK' && res.job) {
      update(res.job);
      refresh();
    }
  };
  return { job, update, cancel };
}

export function useAIDiag(profile: string, activation: string, scope: string) {
  const { status, history, refresh } = useAIHistory(profile, activation);
  const base = `${profile}|${activation}`;
  const { job, update, cancel } = useAIJob(
    scope ? `${base}|${scope}` : base,
    refresh,
  );
  const startInProgress = useRef(false);
  const ask = async (
    binding: AIBindingInput,
    scope: string,
    question: string,
  ) => {
    if (startInProgress.current) return;
    startInProgress.current = true;
    const res = await aiDiagAPI
      .askStart({
        profile,
        activation,
        ...binding,
        scope,
        question,
      })
      .catch(() => undefined);
    startInProgress.current = false;
    if (res?.code === 'OK' && res.job) {
      update(res.job);
      if (res.job.state !== 'RUNNING') refresh();
      return;
    }
    update({
      id: '',
      state: 'FAILED',
      provider: binding.provider,
      provider_label: binding.provider,
      scope,
      question,
      elapsed_sec: 0,
      error: 'Não foi possível iniciar a consulta à IA.',
    });
  };
  return { status, history, job, ask, cancel, refresh };
}
