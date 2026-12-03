import { useCallback, useEffect, useState } from 'react';
import { access, type Result } from '../../../platform/wails/access';
import {
  collectorAPI,
  type CollectorInstallRequest,
} from '../../../platform/wails/collector';
import type { CollectorJourney } from './collector-journey-context';

export type InstallStep =
  | 'account'
  | 'company'
  | 'server'
  | 'identity'
  | 'collector-admin'
  | 'existing'
  | 'install'
  | 'recovery';
export type ServerIdentity = Awaited<
  ReturnType<typeof collectorAPI.serverIdentity>
>;
export type InstallProgress = Awaited<
  ReturnType<typeof collectorAPI.installProgress>
>;

export function useCollectorInstall(
  mode: CollectorJourney,
  host: string,
  accept: (result?: Result) => void,
) {
  const [step, setStep] = useState<InstallStep>(initialStep(mode));
  const [data, setData] = useState<CollectorInstallRequest>({
    Host: host,
    Port: 22,
    ServerUser: '',
    ServerPassword: '',
    UseAgent: false,
    Fingerprint: '',
    Admin: '',
    AdminPassword: '',
    Company: '',
    Action: installAction(mode),
  });
  const [local, setLocal] = useState(false);
  const [identity, setIdentity] = useState<ServerIdentity>();
  const [progress, setProgress] = useState<InstallProgress>();
  const [recovery, setRecovery] = useState<Result>();
  const [status, setStatus] = useState({ busy: false, error: '' });
  const patch = (next: Partial<CollectorInstallRequest>) =>
    setData((value) => ({ ...value, ...next }));
  const run = async (operation: () => Promise<void>) => {
    setStatus({ busy: true, error: '' });
    try {
      await operation();
    } catch {
      setStatus({
        busy: true,
        error: 'Não foi possível completar a operação.',
      });
    } finally {
      setStatus((value) => ({ ...value, busy: false }));
    }
  };
  const error = (code: string) =>
    setStatus({ busy: false, error: installError(code) });
  const onFinished = useCallback((latest: InstallProgress) => {
    setData((value) => ({ ...value, ServerPassword: '', AdminPassword: '' }));
    if (latest.Code === 'COLLECTOR_EXISTS') setStep('existing');
  }, []);
  useInstallProgress(step, setProgress, onFinished);
  const finish = () => {
    const result = progress?.Result as Result | undefined;
    if (!result?.authenticated) {
      accept();
      return;
    }
    if (result.recovery) {
      setRecovery(result);
      setStep('recovery');
    } else accept(result);
  };
  return {
    step,
    setStep,
    data,
    patch,
    local,
    setLocal,
    identity,
    setIdentity,
    progress,
    setProgress,
    recovery,
    setRecovery,
    status,
    run,
    error,
    finish,
    accept,
    mode,
  };
}

function installAction(mode: CollectorJourney) {
  if (mode === 'update' || mode === 'migrate') return mode;
  return 'install';
}

function initialStep(mode: CollectorJourney): InstallStep {
  if (mode === 'admin') return 'account';
  if (mode === 'company') return 'company';
  return 'server';
}

function useInstallProgress(
  step: InstallStep,
  setProgress: (value: InstallProgress) => void,
  onFinished: (value: InstallProgress) => void,
) {
  useEffect(() => {
    if (step !== 'install') return;
    let alive = true;
    let timer: ReturnType<typeof setTimeout>;
    async function poll() {
      try {
        const result = await collectorAPI.installProgress();
        if (!alive) return;
        setProgress(result);
        if (!result.Running && result.Code) {
          onFinished(result);
          return;
        }
      } catch {
        /* A subsequent read picks up the active job. */
      }
      if (alive) timer = setTimeout(() => void poll(), 400);
    }
    void poll();
    return () => {
      alive = false;
      clearTimeout(timer);
    };
  }, [step, setProgress, onFinished]);
}

export type InstallState = ReturnType<typeof useCollectorInstall>;

export async function prepareCollectorServer(s: InstallState) {
  const identity = await collectorAPI.serverIdentity(
    s.data.Host.trim(),
    s.data.Port,
  );
  if (identity.Code !== 'OK') {
    s.error(identity.Code);
    return;
  }
  s.setIdentity(identity);
  s.patch({ Host: s.data.Host.trim(), Fingerprint: identity.Fingerprint });
  s.setStep('identity');
}

export async function beginCollectorInstall(s: InstallState) {
  const started = collectorAPI.beginInstall(s.data);
  s.patch({ ServerPassword: '' });
  const code = await started;
  if (code !== 'OK') {
    s.error(code);
    return;
  }
  s.setProgress(undefined);
  s.setStep('install');
}

export async function createLocalCompany(s: InstallState) {
  if (s.mode === 'admin') {
    const result = await access.register(s.data.Admin, s.data.AdminPassword);
    if (result.code !== 'OK') {
      s.error(result.code);
      return;
    }
    s.setRecovery(result);
    s.setStep('recovery');
    return;
  }
  const result = await collectorAPI.createLocal(s.data.Company);
  if (result.code === 'OK') s.accept(result);
  else s.error(result.code);
}

export async function finishRecovery(s: InstallState) {
  if (s.recovery?.authenticated) {
    const code = await collectorAPI.acknowledgeInstall();
    if (code !== 'OK') {
      s.error(code);
      return;
    }
    s.accept(s.recovery);
    return;
  }
  const ack = await access.ackRecovery();
  if (ack.code !== 'OK') {
    s.error(ack.code);
    return;
  }
  const login = await access.login(s.data.Admin, s.data.AdminPassword, true);
  if (login.code !== 'OK') {
    s.error(login.code);
    return;
  }
  const company = await collectorAPI.createLocal(s.data.Company);
  if (company.code === 'OK') s.accept(company);
  else s.error(company.code);
}

export function installError(code: string) {
  switch (code) {
    case 'TRUST_CHANGED':
      return 'A identidade do servidor mudou. Confira a impressão digital.';
    case 'COLLECTOR_SSH_AUTH_FAILED':
      return 'O servidor recusou o acesso SSH. Confira o usuário e a forma de acesso.';
    case 'UNAUTHENTICATED':
      return 'Usuário ou senha recusados.';
    case 'COLLECTOR_NOT_REGISTERED':
      return 'Este computador precisa de um convite para entrar neste coletor.';
    case 'SERVICE_UNAVAILABLE':
      return 'Não foi possível acessar o serviço. Confira a VPN.';
    case 'INVALID_REQUEST':
      return 'Confira os dados informados.';
    default:
      return 'Não foi possível concluir esta etapa.';
  }
}
