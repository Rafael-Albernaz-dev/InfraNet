import type { Device } from '../src/features/equipment/equipment-api';
import {
  RadioCodes,
  RadioRoles,
  RadioTransports,
} from '../src/features/equipment/radio-contract';
import { groupPath } from '../src/features/equipment/groups';
import { visualGroups } from './inventory-layout-fixture';

// Synthetic records from the equipment and groups scenes in the 12.15 wireframe.
const records = [
  [
    'CCR-CENTRO',
    'concentrator',
    '192.0.2.1',
    'RouterOS 6.49',
    'CCR1036',
    '12 d 4 h',
    'há 12 s',
    'ONLINE',
    'Região Centro',
    '',
    '',
    'leitura-concentrador',
    '52',
    '8',
    '8 %',
    '41 %',
  ],
  [
    'CCR-NORTE',
    'concentrator',
    '192.0.2.2',
    'RouterOS 7.14',
    'CCR2004',
    '40 d 2 h',
    'há 31 s',
    'ONLINE',
    'Região Norte',
    '',
    '',
    'leitura-concentrador',
    '11',
    '1',
    '5 %',
    '22 %',
  ],
  [
    'AP-NORTE',
    RadioRoles.ap,
    '192.0.2.20',
    'RouterOS 6.48',
    'RB912UAG',
    '30 d 1 h',
    'há 48 s',
    'ONLINE',
    'Região Norte › Torre Norte › Painel 04',
    '',
    '',
    'leitura-radio',
    '18',
    '2',
    '14 %',
    '33 %',
  ],
  [
    'AP-SUL',
    RadioRoles.ap,
    '192.0.2.21',
    'RouterOS 6.48',
    'RB912UAG',
    '',
    'há 9 h',
    'OFFLINE',
    'Região Sul › Torre Sul',
    '',
    '',
    'leitura-radio',
    '',
    '',
    '',
    '',
  ],
  [
    'CPE-0001',
    RadioRoles.cpe,
    '198.51.100.10',
    'RouterOS 6.47',
    'SXT Lite5',
    '3 d 7 h',
    'há 21 min',
    'ONLINE',
    'Região Norte › Torre Norte › Painel 04',
    '',
    '',
    'leitura-radio',
    '',
    '',
    '5 %',
    '28 %',
  ],
  [
    'CPE-0002',
    RadioRoles.cpe,
    '198.51.100.13',
    'airOS 8.7',
    'LiteBeam 5AC',
    '9 d 2 h',
    'há 17 min',
    'ONLINE',
    'Região Norte › Torre Norte › Painel 04',
    '',
    '',
    'leitura-radio',
    '',
    '',
    '11 %',
    '51 %',
  ],
  [
    'CPE-0003',
    RadioRoles.cpe,
    '198.51.100.14',
    '',
    '',
    '',
    'Ainda sem leitura',
    'SEM ACESSO',
    'Região Norte › Torre Norte › Painel 04',
    '',
    'senha',
    'leitura-radio',
    '',
    '',
    '',
    '',
  ],
  [
    'CPE-0004',
    RadioRoles.cpe,
    '198.51.100.15',
    'RouterOS 6.47',
    'SXT Lite5',
    '',
    'há 2 d',
    'SEM ACESSO',
    'Região Norte › Torre Norte › Painel 04',
    '',
    'chave',
    'leitura-radio',
    '',
    '',
    '',
    '',
  ],
  [
    'CPE-0005',
    RadioRoles.cpe,
    '198.51.100.20',
    'airOS XW v6.0.4',
    'LiteBeam M5',
    '1 d 16 h',
    'há 2 s',
    'ONLINE',
    'Região Norte › Torre Norte › Painel 04',
    '',
    '',
    'leitura-radio',
    '',
    '',
    '8 %',
    '37 %',
  ],
  [
    'CPE-0006',
    RadioRoles.cpe,
    '192.0.2.86',
    'WOM 8.7b',
    'WOM 5A MiMo',
    '2 d 4 h',
    'há 2 s',
    'ONLINE',
    'Região Norte › Torre Norte › Painel 04',
    '',
    '',
    'cpe-intelbras',
    '',
    '',
    '',
    '',
  ],
  [
    'CPE-0007',
    RadioRoles.cpe,
    '',
    'airOS XW v6.3.22',
    'LiteBeam M5',
    '',
    'há 14 min',
    'PROCURANDO',
    'Região Norte › Torre Norte › Painel 04',
    '',
    '',
    'leitura-radio',
    '',
    '',
    '',
    '',
  ],
  [
    'PTP-0001',
    RadioRoles.ptp,
    '192.0.2.50',
    'RouterOS 6.49',
    'LHG XL 5',
    '45 d 2 h',
    'há 1 h',
    'ONLINE',
    'Região Centro',
    '',
    '',
    'leitura-ptp',
    '',
    '',
    '3 %',
    '22 %',
  ],
  [
    'mikrotik-90',
    RadioRoles.ap,
    '192.0.2.90',
    'RouterOS 6.48',
    'RB912UAG',
    '6 d 3 h',
    'há 52 s',
    'ONLINE',
    'Região Centro',
    'MikroTik',
    '',
    'leitura-radio',
    '7',
    '0',
    '9 %',
    '30 %',
  ],
  [
    'mikrotik-91',
    RadioRoles.ptp,
    '192.0.2.91',
    'RouterOS 6.48',
    'LHG XL 5',
    '6 d 3 h',
    'há 1 h',
    'ONLINE',
    'Região Centro',
    'MikroTik',
    '',
    'leitura-ptp',
    '',
    '',
    '4 %',
    '19 %',
  ],
  [
    'SW-NORTE',
    'switch',
    '192.0.2.60',
    '',
    'Modelo-Y',
    '',
    'Ainda sem leitura',
    'ONLINE',
    'Região Norte › Torre Norte',
    '',
    '',
    '',
    '',
    '',
    '',
    '',
  ],
  [
    'ENERGIA-NORTE',
    'power-monitor',
    '192.0.2.70',
    '',
    'Modelo-Z',
    '',
    'Ainda sem leitura',
    'ONLINE',
    'Região Norte › Torre Norte',
    '',
    '',
    '',
    '',
    '',
    '',
    '',
  ],
  [
    '192.0.2.80',
    'other',
    '192.0.2.80',
    '',
    '',
    '',
    'Ainda sem leitura',
    'OFFLINE',
    '',
    '',
    '',
    'leitura-radio',
    '',
    '',
    '',
    '',
  ],
];

const seconds: Record<string, number> = { s: 1, min: 60, h: 3600, d: 86400 };
const observedAt = (time: number, age: string) => {
  const m = age.match(/^há (\d+) (s|min|h|d)$/);
  return m
    ? new Date(time - Number(m[1]) * seconds[m[2]] * 1000).toISOString()
    : '';
};
const percentage = (value: string) =>
  value ? Number.parseFloat(value) : undefined;

const accessCode: Record<string, string> = {
  chave: 'TRUST_CHANGED',
  senha: RadioCodes.REMOTE_AUTH_FAILED,
};

function pulseTimes(id: string, now: string, state: string, at: string) {
  const online = state === 'ONLINE' || state === 'SEM ACESSO';
  const lastReply = id === 'AP-SUL' ? '2026-11-11T22:47:00-03:00' : '';
  return {
    state: online ? 'ONLINE' : 'OFFLINE',
    checked_at: now,
    since: at || now,
    last_reply: online ? now : lastReply,
  };
}

function registrationCounts(
  role: string,
  online: string,
  offline: string,
  at: string,
) {
  if (role === 'concentrator' && online)
    return { online: Number(online), offline: Number(offline), at };
}

function resources(cpu: string, memory: string) {
  const size = 100 * 1024 ** 3;
  const percent = percentage(memory);
  return {
    cpu_percent: percentage(cpu),
    free_memory_bytes:
      percent == null ? undefined : (size * (100 - percent)) / 100,
    total_memory_bytes: percent == null ? undefined : size,
  };
}

export function rev1215Inventory(time: number): Device[] {
  return records.map((row): Device => {
    const [
      id,
      role,
      address,
      version,
      board,
      uptime,
      age,
      state,
      path,
      identity,
      reason,
      credential,
      online,
      offline,
      cpu,
      memory,
    ] = row;
    const group = visualGroups.find(
      (g) => groupPath(visualGroups, g.id) === path,
    );
    const at = observedAt(time, age);
    const now = new Date(time).toISOString();
    const code = accessCode[reason] || RadioCodes.CPE_SEARCHING;
    return {
      id,
      name: identity ? `${identity} (${address})` : id,
      role,
      address,
      port: 22,
      revision: 1,
      active: id !== 'ENERGIA-NORTE',
      transport: RadioTransports.ssh,
      credential_id: credential.replace('leitura-', ''),
      fingerprint: version ? 'SHA256:xxxx…xxxx' : '',
      trust_origin: '',
      group_id: group?.id || '',
      group_path: path,
      pulse: pulseTimes(id, now, state, at),
      maintenance:
        id === 'AP-SUL'
          ? {
              until: new Date(time + 6 * 3600_000).toISOString(),
              reason: 'troca de rádio',
            }
          : undefined,
      access_failure:
        state === 'SEM ACESSO' || state === 'PROCURANDO'
          ? { code, at: now }
          : undefined,
      pppoe: registrationCounts(role, online, offline, at),
      radio_summary:
        role === RadioRoles.ap && online
          ? {
              clients: Number(online),
              observed_at: at,
              version,
              uptime: uptime.replaceAll(' ', ''),
              cpu: percentage(cpu),
            }
          : undefined,
      result:
        version || board
          ? {
              identity: identity || id,
              family: version.startsWith('RouterOS 7') ? 'v7' : 'v6',
              board,
              version,
              uptime: uptime.replaceAll(' ', ''),
              ...resources(cpu, memory),
              observed_at: at,
              source: 'SSH',
              quality: 'complete',
            }
          : undefined,
    } as Device;
  });
}
