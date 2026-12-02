import type { Props } from './equipment-detail';

export function runningEquipmentQuery(p: Props) {
  const job = p.job;
  return job?.state === 'RUNNING' && job.device_id === p.selected.id
    ? job
    : undefined;
}

export function equipmentReadBlockReason(p: Props) {
  if (!p.connected) return 'Sem conexão com o serviço.';
  if (!p.selected.active) return 'Equipamento inativo.';
  if (!p.selected.credential_id) return 'Selecione uma credencial em Acesso.';
  if (!p.ready) return 'Carregando dados do equipamento.';
  if (!p.vault) return 'Cofre bloqueado.';
  if (runningEquipmentQuery(p)) return 'Coleta em andamento neste equipamento.';
  if ((p.busy || p.locked) && p.job?.state !== 'RUNNING')
    return 'Operação em andamento.';
  return '';
}

export function equipmentReadBlocked(p: Props) {
  return p.locked || Boolean(equipmentReadBlockReason(p));
}

export function equipmentQueryRunning(p: Props) {
  return p.busy || Boolean(runningEquipmentQuery(p));
}
