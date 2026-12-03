import type { LogRow } from '../../platform/wails/presentation';
import type { TableShowConfig } from '../../shared/ui/table-model';

const LOGIN_LOGOUT_RE = /\blogged (in|out)\b/i;
const SCRIPT_CHANGE_RE = /\bby script\b/i;

/**
 * Returns data attributes used by the "Mostrar" filter for a log row.
 */
export function logShowRowAttrs(row: LogRow) {
  const isOwn = Boolean(row.own);
  const isLoginLogout =
    !isOwn &&
    row.category === 'access' &&
    LOGIN_LOGOUT_RE.test(row.message || '');
  const isScript = SCRIPT_CHANGE_RE.test(row.message || '');
  return {
    'data-severity': row.severity || 'info',
    'data-category': row.category || '',
    'data-own': isOwn ? 'true' : 'false',
    'data-user-access': isLoginLogout ? 'true' : 'false',
    'data-script': isScript ? 'true' : 'false',
  };
}

/**
 * Shared "Mostrar" dropdown configuration for both Equipamento › Log and Eventos › Logs.
 */
export const LOG_SHOW_CONFIG: TableShowConfig = {
  key: 'log',
  items: [
    {
      id: 'erros',
      label: 'Erros',
      defaultShown: true,
      matches: (r) => r.props['data-severity'] === 'error',
    },
    {
      id: 'avisos',
      label: 'Avisos',
      defaultShown: true,
      matches: (r) => r.props['data-severity'] === 'warning',
    },
    {
      id: 'informativos',
      label: 'Informativos',
      defaultShown: true,
      matches: (r) => {
        const sev = r.props['data-severity'];
        return sev !== 'error' && sev !== 'warning';
      },
    },
    {
      id: 'entradas_usuarios',
      label: 'Entradas e saídas de usuários',
      defaultShown: true,
      matches: (r) => r.props['data-user-access'] === 'true',
    },
    {
      id: 'acessos_infranet',
      label: 'Acessos do próprio InfraNet',
      defaultShown: false,
      note: 'login e saída do usuário da credencial do app, vindos do coletor ou deste computador',
      matches: (r) => r.props['data-own'] === 'true',
    },
    {
      id: 'script_erp',
      label: 'Mudanças feitas por script (ERP)',
      defaultShown: true,
      matches: (r) => r.props['data-script'] === 'true',
    },
  ],
};
