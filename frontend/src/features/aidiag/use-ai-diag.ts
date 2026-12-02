import { useCallback, useEffect, useRef, useState } from 'react';
import {
  aiDiagAPI,
  type AIAskJob,
  type AIAskResult,
  type AIHistoryItem,
  type AIHistoryResult,
  type AIProviderStatus,
  type AIStatusResult,
} from '../../platform/wails/aidiag';
import { shareInFlight } from '../../shared/in-flight';
import { getCachedAIJob, setCachedAIJob } from './ai-diag-state';

const HISTORY_POLL_MS = 10_000;
const JOB_POLL_MS = 1_000;

const shareStatus = shareInFlight<AIStatusResult>();
const shareHistory = shareInFlight<AIHistoryResult>();
const shareJobStatus = shareInFlight<AIAskResult>();

export function useAIDiag(profile: string, activation: string) {
  const [clis, setClis] = useState<AIProviderStatus[]>([]);
  const [statusLoaded, setStatusLoaded] = useState(false);
  const [history, setHistory] = useState<AIHistoryItem[]>([]);
  const [job, setJobState] = useState<AIAskJob | undefined>(() =>
    getCachedAIJob(profile),
  );
  const jobRef = useRef<AIAskJob | undefined>(job);

  const updateJob = useCallback(
    (next: AIAskJob | undefined) => {
      jobRef.current = next;
      setJobState(next);
      setCachedAIJob(profile, next);
    },
    [profile],
  );

  const loadStatusAndHistory = useCallback(async () => {
    try {
      const [st, hist] = await Promise.all([
        shareStatus('status', () => aiDiagAPI.status()),
        shareHistory(`${profile}|${activation}`, () =>
          aiDiagAPI.history(profile, activation),
        ),
      ]);
      if (st.code === 'OK') setClis(st.clis || []);
      if (hist.code === 'OK') setHistory(hist.items || []);
    } finally {
      setStatusLoaded(true);
    }
  }, [profile, activation]);

  useEffect(() => {
    void loadStatusAndHistory();
    const timer = setInterval(() => {
      void loadStatusAndHistory();
    }, HISTORY_POLL_MS);
    return () => clearInterval(timer);
  }, [loadStatusAndHistory]);

  useEffect(() => {
    if (!job || job.state !== 'RUNNING') return;
    let alive = true;
    const poll = async () => {
      const res = await shareJobStatus(job.id, () =>
        aiDiagAPI.askStatus(job.id),
      );
      if (!alive || res.code !== 'OK' || !res.job) return;
      updateJob(res.job);
      if (res.job.state !== 'RUNNING') {
        void loadStatusAndHistory();
      }
    };
    const timer = setInterval(() => void poll(), JOB_POLL_MS);
    return () => {
      alive = false;
      clearInterval(timer);
    };
  }, [job, updateJob, loadStatusAndHistory]);

  const ask = useCallback(
    async (provider: string, scope: string, question: string) => {
      const res = await aiDiagAPI.askStart({
        profile,
        activation,
        provider,
        model: '',
        scope,
        question,
      });
      if (res.code === 'OK' && res.job) {
        updateJob(res.job);
      } else {
        updateJob({
          id: '',
          state: 'FAILED',
          provider,
          provider_label: provider,
          scope,
          question,
          elapsed_sec: 0,
          error: 'Não foi possível iniciar a consulta à IA.',
        });
      }
    },
    [profile, activation, updateJob],
  );

  const cancel = useCallback(async () => {
    const current = jobRef.current;
    if (!current?.id) return;
    const res = await aiDiagAPI.askCancel(current.id);
    if (res.code === 'OK' && res.job) {
      updateJob(res.job);
      void loadStatusAndHistory();
    }
  }, [updateJob, loadStatusAndHistory]);

  return { clis, statusLoaded, history, job, ask, cancel };
}
