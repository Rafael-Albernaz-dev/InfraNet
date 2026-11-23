import { useEffect, useEffectEvent, useState } from 'react';
import {
  radioAPI,
  type CPEBindStage,
  type RadioInput,
  type RadioResult,
} from '../equipment/radio-api';
import { radioMessage } from './radio-messages';
import { RadioCodes } from '../equipment/radio-contract';

type JobProps = {
  profile: string;
  activation: string;
  installed: (id: string) => void;
};
type Result = {
  operation: string;
  stage?: CPEBindStage;
  error?: string;
  refused?: string;
};

function checkBindResponse(
  result: RadioResult,
  { profile, activation }: JobProps,
) {
  if (result.code !== 'OK') throw Error(radioMessage(result.code));
  if (result.profile_id !== profile || result.activation_id !== activation)
    throw Error('O perfil mudou.');
}

function watchCPEBind(
  p: JobProps,
  input: RadioInput,
  setResult: (result: Result) => void,
) {
  const { profile, activation, installed } = p;
  let alive = true;
  let job = '';
  let stage: CPEBindStage | undefined;
  let finished = false;
  let statusTimeouts = 0;
  let timer: ReturnType<typeof setTimeout> | undefined;
  const cancel = () =>
    job
      ? radioAPI.cancel(profile, activation, job)
      : radioAPI.cancelOperation(
          profile,
          activation,
          input.device_id,
          input.operation_id,
        );
  const fail = (error: unknown) => {
    if (alive)
      setResult({
        operation: input.operation_id,
        stage,
        error: String(error instanceof Error ? error.message : error),
      });
  };
  const poll = async () => {
    try {
      const result = await radioAPI.status(profile, activation, job);
      if (!alive) return;
      if (result.code === 'DEADLINE_EXCEEDED' && statusTimeouts < 2) {
        statusTimeouts++;
        timer = setTimeout(() => void poll(), 300);
        return;
      }
      checkBindResponse(result, p);
      statusTimeouts = 0;
      const status = result.data?.job;
      if (!status) throw Error('O serviço não retornou o estado do vínculo.');
      stage = bindStage(status.cpe_bind_stage) || stage;
      if (status.state === 'RUNNING') {
        setResult({ operation: input.operation_id, stage });
        timer = setTimeout(() => void poll(), 300);
        return;
      }
      finished = true;
      const linked = result.data?.link?.cpe_id;
      if (status.code === 'OK' && linked) {
        installed(linked);
      } else {
        setResult({
          operation: input.operation_id,
          stage,
          error: bindMessage(status.code, stage),
          refused:
            status.code === RadioCodes.REMOTE_AUTH_FAILED ? job : undefined,
        });
      }
    } catch (error) {
      fail(error);
    }
  };
  void radioAPI
    .start(profile, activation, input)
    .then((result) => {
      job = result.data?.job?.id || '';
      if (!alive) return void cancel().catch(() => {});
      checkBindResponse(result, p);
      if (!job) throw Error('Não foi possível iniciar a leitura.');
      stage = bindStage(result.data?.job?.cpe_bind_stage);
      setResult({ operation: input.operation_id, stage });
      void poll();
    })
    .catch(fail);
  return () => {
    alive = false;
    clearTimeout(timer);
    if (!finished) void cancel().catch(() => {});
  };
}

function bindStage(value?: string): CPEBindStage | undefined {
  switch (value) {
    case 'ap_registration':
    case 'cpe_read':
    case 'wlan_check':
    case 'save_link':
      return value;
  }
}

function bindMessage(code: string, stage?: CPEBindStage) {
  if (code === RadioCodes.CPE_LINK_MISMATCH)
    return 'O MAC da WLAN lido na CPE difere do MAC visto no AP. Confira o IP de gerência da antena.';
  if (code === 'DEADLINE_EXCEEDED') {
    if (stage === 'cpe_read')
      return 'A CPE demorou a responder por SSH. Confira o IP de gerência, a porta SSH e o acesso pela rede ou VPN.';
    if (stage === 'ap_registration')
      return 'A verificação dos dados do AP excedeu o tempo de espera. Atualize a aba Clientes do AP e tente novamente.';
    if (stage === 'save_link')
      return 'O cadastro local não confirmou a gravação a tempo. Reabra o cliente para conferir se o vínculo foi salvo.';
  }
  return radioMessage(code);
}

export function useCPEBindJob(p: JobProps, input?: RadioInput) {
  const [result, setResult] = useState<Result>();
  const { profile, activation } = p;
  const installed = useEffectEvent(p.installed);
  useEffect(() => {
    if (input)
      return watchCPEBind(
        { profile, activation, installed: (id) => installed(id) },
        input,
        setResult,
      );
  }, [profile, activation, input]);
  const current =
    result?.operation === input?.operation_id ? result : undefined;
  return { result: current, busy: !!input && !current?.error };
}
