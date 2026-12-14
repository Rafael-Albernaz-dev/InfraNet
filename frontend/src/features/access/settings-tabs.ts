export type SettingsTab =
  'conta' | 'coletor' | 'pulso' | 'saude' | 'rede' | 'ia' | 'usuarios';

const ALL_SETTINGS_TABS: readonly (readonly [SettingsTab, string])[] = [
  ['conta', 'Conta'],
  ['coletor', 'Coletor'],
  ['saude', 'Saúde da coleta'],
  ['pulso', 'Ping e leitura'],
  ['rede', 'Serviço de Rede'],
  ['ia', 'Inteligência artificial'],
  ['usuarios', 'Usuários'],
];

export function visibleSettingsTabs(
  onServer: boolean,
  technician: boolean,
): (readonly [SettingsTab, string])[] {
  return ALL_SETTINGS_TABS.filter(([key]) => {
    if (!onServer && (key === 'saude' || key === 'usuarios')) return false;
    if (technician && key === 'usuarios') return false;
    return true;
  });
}

export function parseSettingsTab(raw?: string): SettingsTab {
  switch (raw) {
    case 'coletor':
    case 'pulso':
    case 'saude':
    case 'rede':
    case 'ia':
    case 'usuarios':
      return raw;
    default:
      return 'conta';
  }
}
