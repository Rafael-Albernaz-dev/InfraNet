import { useEffect, useState } from 'react';
import {
  radioAPI,
  type CPEBindStage,
  type RadioInput,
  type RadioResult,
} from '../equipment/radio-api';
import { radioMessage } from './radio-messages';
import { RadioCodes } from '../equipment/radio-contract';

export type CPEBindFailureKind =
  'senha' | 'firmware' | 'prazo' | 'mac' | 'other';

export const BIND_STEP_ORDER: readonly CPEBindStage[] = [
  'ap_registration',
  'cpe_read',
  'wlan_check',
  'save_link',
];

export const BIND_STEP_LABELS: Record<CPEBindStage, string> = {
  ap_registration: 'Confirmar a estação na Registration do AP',
  cpe_read: 'Conectar por SSH e ler modelo, firmware e sinal',
  wlan_check: 'Conferir o MAC da WLAN com o MAC visto no AP',
  save_link: 'Salvar o vínculo no InfraNet',
};

type JobProps = {
  profile: string;
  activation: string;
};
type Result = {
  operation: string;
  stage?: CPEBindStage;
  error?: string;
  unconfirmed?: boolean;
  failureKind?: CPEBindFailureKind;
  firmwareError?: string;
  sshHelp?: boolean;
  refused?: string;
  linked?: string;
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
  const { profile, activation } = p;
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
      setResult(
        finishBind(result, input.operation_id, status.code, job, stage),
      );
    } catch (error) {
      fail(error);
    }
  };
  void radioAPI
    .start(profile, activation, input)
    .then((result) => {
      job = result.data?.job?.id || '';
      if (!alive) return void cancel().catch(() => {});
      if (result.code === RadioCodes.LINK_UNCONFIRMED) {
        finished = true;
        setResult({
          operation: input.operation_id,
          error: radioMessage(result.code),
          unconfirmed: true,
        });
        return;
      }
      checkBindResponse(result, p);
      if (!job) throw Error('Não foi possível iniciar a leitura.');
      stage = bindStage(result.data?.job?.cpe_bind_stage) || 'ap_registration';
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

function classifyFailure(
  code: string,
  stage?: CPEBindStage,
): CPEBindFailureKind {
  if (code === RadioCodes.REMOTE_AUTH_FAILED) return 'senha';
  if (code === RadioCodes.UNSUPPORTED && stage === 'cpe_read')
    return 'firmware';
  if (code === RadioCodes.CPE_LINK_MISMATCH) return 'mac';
  if (stage === 'cpe_read' && isSSHUnavailable(code)) return 'prazo';
  return 'other';
}

function finishBind(
  result: RadioResult,
  operation: string,
  code: string,
  job: string,
  stage?: CPEBindStage,
): Result {
  const linked = result.data?.link?.cpe_id;
  if (code === 'OK' && linked) return { operation, stage, linked };
  const error = bindMessage(code, stage, result.data?.cpe_note);
  return {
    operation,
    stage,
    error,
    failureKind: classifyFailure(code, stage),
    firmwareError:
      stage === 'cpe_read' && code === RadioCodes.UNSUPPORTED
        ? error
        : undefined,
    sshHelp: stage === 'cpe_read' && isSSHUnavailable(code),
    refused: code === RadioCodes.REMOTE_AUTH_FAILED ? job : undefined,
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

function isSSHUnavailable(code: string) {
  return [
    'DEADLINE_EXCEEDED',
    'CONNECT_FAILED',
    RadioCodes.CPE_UNREACHABLE,
  ].includes(code);
}

function bindMessage(code: string, stage?: CPEBindStage, firmware?: string) {
  if (code === RadioCodes.UNSUPPORTED && stage === 'cpe_read')
    return firmware
      ? `Firmware não suportado pelo InfraNet: ${firmware}`
      : 'Firmware não suportado pelo InfraNet';
  if (code === RadioCodes.CPE_LINK_MISMATCH)
    return 'O MAC da WLAN lido na CPE difere do MAC visto no AP. Confira o IP de gerência da antena.';
  if (stage === 'cpe_read' && isSSHUnavailable(code)) {
    return code === 'DEADLINE_EXCEEDED'
      ? 'A CPE demorou a responder por SSH.'
      : 'Não foi possível conectar à CPE por SSH.';
  }
  if (code === 'DEADLINE_EXCEEDED') {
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
  useEffect(() => {
    if (input) return watchCPEBind({ profile, activation }, input, setResult);
  }, [profile, activation, input]);
  const current =
    result?.operation === input?.operation_id ? result : undefined;
  return {
    result: current,
    busy: !!input && !current?.error && !current?.linked,
  };
}
