export const sessionTabs = [
  ['information', 'Resumo'],
  ['traffic', 'Tráfego'],
  ['history', 'Histórico'],
  ['link', 'Enlace'],
  ['registration', 'Cadastro'],
] as const;

export type SessionDetailTab = (typeof sessionTabs)[number][0];
