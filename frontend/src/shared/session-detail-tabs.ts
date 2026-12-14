export const sessionTabs = [
  ['information', 'Resumo'],
  ['traffic', 'Tráfego'],
  ['history', 'Conexões'],
  ['log', 'Log PPP'],
  ['events', 'Eventos'],
  ['link', 'Enlace'],
  ['registration', 'Cadastro'],
] as const;

export type SessionDetailTab = (typeof sessionTabs)[number][0];
