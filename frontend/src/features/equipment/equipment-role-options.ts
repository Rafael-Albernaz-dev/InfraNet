import { RadioRoles } from './radio-contract';

export const roleGroups: ReadonlyArray<
  readonly [string, ReadonlyArray<readonly [string, string]>]
> = [
  [
    'Rede',
    [
      ['concentrator', 'Concentrador'],
      ['edge', 'Roteador de borda'],
      ['switch', 'Switch'],
    ],
  ],
  [
    'Rádio',
    [
      [RadioRoles.ap, 'AP'],
      ['station', 'ST'],
      [RadioRoles.ptp, 'PTP'],
      [RadioRoles.cpe, 'CPE'],
    ],
  ],
  [
    'Energia',
    [
      ['power-monitor', 'Monitor de energia'],
      ['ups', 'Nobreak'],
      ['rectifier', 'Retificadora ou fonte'],
      ['solar-controller', 'Controlador solar'],
      ['battery-monitor', 'Monitor de bateria'],
    ],
  ],
  ['Outros', [['other', 'Outro']]],
];

export const driverOwners: Record<string, string> = {
  station: 'L07-DRV',
  edge: 'L08-B',
  switch: 'L-REDE',
  'power-monitor': 'L-ENERGIA',
  ups: 'L-ENERGIA',
  rectifier: 'L-ENERGIA',
  'solar-controller': 'L-ENERGIA',
  'battery-monitor': 'L-ENERGIA',
};

export const DEVICE_TABS: Record<string, string[]> = {
  concentrator: [
    'Resumo',
    'PPP',
    'Interfaces',
    'IP',
    'Firewall',
    'Sistema',
    'Monitoramento',
    'Log',
    'Configuração',
    'Acesso',
  ],
  [RadioRoles.ap]: [
    'Resumo',
    'Clientes',
    'Rádio',
    'Interfaces',
    'IP',
    'Sistema',
    'Monitoramento',
    'Log',
    'Configuração',
    'Acesso',
  ],
  [RadioRoles.cpe]: [
    'Resumo',
    'Enlace',
    'Cliente',
    'Roteador',
    'Log',
    'Configuração',
    'Acesso',
  ],
  [RadioRoles.ptp]: ['Resumo', 'Enlace', 'Configuração', 'Acesso'],
  edge: ['Resumo', 'Sistema', 'Acesso'],
  other: ['Resumo', 'Acesso'],
};
