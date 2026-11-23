import type { Device } from '../equipment/equipment-api';
import { equipmentMessage } from '../equipment/equipment-api';
import { pendingPPPoE as pending } from '../access/equipment-receipts';
import type { PPResult } from '../../platform/wails/presentation';
import type { PPQuery } from '../../platform/wails/pppoe-types';
import { pppoeAPI as api } from '../../platform/wails/presentation';
import { RadioCodes } from '../equipment/radio-contract';

export function ppReadMessage(code: string) {
  if (code === 'PARTIAL')
    return 'Não foi possível concluir esta leitura. Tente novamente.';
  return code === RadioCodes.UNSUPPORTED
    ? 'Esta leitura não está disponível neste formato, versão ou permissão.'
    : equipmentMessage(code);
}

export const freshQuery = (): PPQuery => ({
  search: '',
  state: '',
  plan: '',
  vlan: '',
  service: '',
  duplicity: '',
  duplicates_only: false,
  sort: '',
  page_size: 50,
  desc: false,
  category: '',
});

export const FRESH_QUERY = freshQuery;

export const pppoeMessage = (r: PPResult) => {
  if (r.error?.reason === 'operation_receipts')
    return 'Limite de 2048 alterações permanentes atingido. Atualizar leituras e exportar continuam disponíveis.';
  return (
    {
      OBSERVATION_UNAVAILABLE:
        'A leitura exibida não está mais disponível. Abra a leitura atual.',
      OBSERVATION_INCOMPATIBLE:
        'As leituras pertencem a contextos incompatíveis.',
      CURSOR_INVALID: 'A página expirou. Volte ao início da lista.',
    }[r.code] || equipmentMessage(r.code)
  );
};

export const pppoeErrorMessage = pppoeMessage;

export type PPRunner = (
  action: () => Promise<PPResult>,
  done?: (r: PPResult) => void,
) => Promise<void>;

export type PPDetailRunner = (
  action: (accept: () => boolean) => Promise<PPResult>,
  done: (r: PPResult) => void,
) => Promise<void>;

export type PPHandlerProps = {
  profile: string;
  activation: string;
  device: Device;
  context: string;
  setError: (s: string) => void;
  setNotice: (s: string) => void;
  setJob: (s: string) => void;
};

export function createUpdateHandler(p: PPHandlerProps, run: PPRunner) {
  return () => {
    const k = p.context + '|collect|' + p.device.revision;
    for (const [key, receipt] of pending)
      if (
        key.startsWith(p.context + '|collect|') &&
        receipt.revision !== undefined &&
        Number.isSafeInteger(receipt.revision) &&
        Number.isSafeInteger(p.device.revision) &&
        receipt.revision < p.device.revision
      )
        pending.delete(key);
    if (!pending.has(k) && pending.size >= 32) {
      p.setError(
        'Há 32 ações com resposta incerta. Reconcilie uma delas no contexto original.',
      );
      return;
    }
    const rec = pending.get(k) || {
      operation: crypto.randomUUID(),
      revision: p.device.revision,
    };
    pending.set(k, rec);
    void run(
      () =>
        api.start(
          p.profile,
          p.activation,
          p.device.id,
          rec.operation,
          p.device.revision,
        ),
      (r) => {
        if (r.data?.job) p.setJob(r.data.job.id);
      },
    );
  };
}
