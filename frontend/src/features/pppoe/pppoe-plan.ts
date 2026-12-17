import { formatRate } from '../equipment/network-format';
import type { PPContext, PPRow } from '../../platform/wails/pppoe-types';

export function sessionPlan(
  context?: PPContext,
  catalogProfile?: string,
): string {
  const profile =
    context?.secret_state === 'active' || context?.secret_state === 'disabled'
      ? context.profile
      : undefined;
  if (profile) return profile;
  if (catalogProfile) return catalogProfile + ' · cadastro PPP';
  return 'Não informado nesta leitura';
}

export function planDiffers(context?: PPContext): boolean {
  if (!context) return false;
  const {
    upload_limit: up,
    download_limit: down,
    profile_upload_limit: planUp,
    profile_download_limit: planDown,
  } = context;
  return (
    [up, down, planUp, planDown].every(
      (rate) => rate !== undefined && rate !== '',
    ) &&
    (up !== planUp || down !== planDown)
  );
}

export function appliedSpeed(context?: PPContext): string {
  if (!context?.download_limit || !context.upload_limit)
    return 'Não informado nesta leitura';
  const down = formatRate(context.download_limit),
    up = formatRate(context.upload_limit);
  const [downValue, downUnit] = down.split(' '),
    [upValue, upUnit] = up.split(' ');
  return downUnit && downUnit === upUnit
    ? `${downValue} / ${upValue} ${downUnit}`
    : `${down} / ${up}`;
}

const missingRegistration =
  'Sem cadastro local no roteador (autentica pelo RADIUS)';

export function registrationPlan(row: PPRow) {
  if (row.catalog_missing) return missingRegistration;
  if (row.catalog_ambiguous)
    return 'Mais de um cadastro no roteador para este login';
  return sessionPlan(row.context, row.catalog_profile);
}

export function registrationClient(row: PPRow) {
  if (row.client) return row.client;
  if (row.catalog_ambiguous)
    return 'Nome não identificado nos cadastros do roteador';
  if (row.catalog_missing) return missingRegistration;
  return 'Não informado nesta leitura';
}
