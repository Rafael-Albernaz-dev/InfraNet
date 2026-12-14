import type {
  Policy,
  PolicyTarget,
} from '../../../platform/wails/pulse-policy';

export const fieldDefinitions = [
  { key: 'ping_seconds', label: 'Ping a cada', unit: 's', min: 10, max: 300 },
  {
    key: 'losses_to_offline',
    label: 'OFFLINE depois de',
    unit: 'pings perdidos',
    min: 3,
    max: 10,
  },
  {
    key: 'read_seconds',
    label: 'Leitura por SSH a cada',
    unit: 's',
    min: 60,
    max: 900,
  },
] as const;

export const policyFields = fieldDefinitions.map(({ key }) => key);
export type PolicyDraft = Record<keyof Policy, string>;
export const policyDraft = (policy: Policy): PolicyDraft => ({
  ping_seconds: String(policy.ping_seconds || ''),
  losses_to_offline: String(policy.losses_to_offline || ''),
  read_seconds: String(policy.read_seconds || ''),
});
export const numericPolicy = (draft: PolicyDraft): Policy => ({
  ping_seconds: Number(draft.ping_seconds),
  losses_to_offline: Number(draft.losses_to_offline),
  read_seconds: Number(draft.read_seconds),
});

export function fieldError(
  key: keyof Policy,
  value: string,
  required: boolean,
) {
  const field = fieldDefinitions.find((entry) => entry.key === key);
  if (!field) return '';
  if (value === '') return required ? `${field.label}: informe um valor.` : '';
  const number = Number(value);
  const unit = key === 'losses_to_offline' ? 'pings' : 's';
  if (!Number.isInteger(number))
    return `${field.label}: use um número inteiro.`;
  if (number < field.min)
    return `${field.label}: mínimo ${field.min} ${unit}. Valores menores esperam a medição de capacidade do coletor.`;
  return number > field.max
    ? `${field.label}: máximo ${field.max} ${unit}.`
    : '';
}

export function policyValidation(value: PolicyDraft, company = false) {
  return fieldDefinitions
    .map(({ key }) => fieldError(key, value[key], company))
    .find(Boolean);
}

export function outageTime(ping: number, losses: number) {
  const seconds = ping * losses;
  if (seconds < 60) return `${seconds} s`;
  return `${Math.floor(seconds / 60)} min${seconds % 60 ? ` ${seconds % 60} s` : ''}`;
}

export const emptyPolicy: Policy = {
  ping_seconds: 0,
  losses_to_offline: 0,
  read_seconds: 0,
};
export const targetId = (target: PolicyTarget) =>
  target.group_id || target.device_id || '';
export const targetType = (target: PolicyTarget) =>
  target.group_id ? 'Grupo' : 'Equipamento';
