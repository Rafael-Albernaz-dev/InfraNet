import type {
  CollectorMachine,
  CollectorUser,
} from '../src/platform/wails/collector';
import {
  collectorHealthFixture,
  readFailingEventRows,
} from './collector-health-fixture-data';
const stamp = '2026-11-30T13:12:00-03:00';
const users: CollectorUser[] = [
  {
    Name: 'admin-01',
    Role: 'admin',
    Disabled: false,
    InviteUntil: '',
    LastAccess: stamp,
    MachineCount: 1,
  },
  {
    Name: 'tecnico-02',
    Role: 'technician',
    Disabled: false,
    InviteUntil: '',
    LastAccess: stamp,
    MachineCount: 2,
  },
  {
    Name: 'tecnico-03',
    Role: 'technician',
    Disabled: false,
    InviteUntil: '2026-12-01T10:15:00-03:00',
    LastAccess: '',
    MachineCount: 0,
  },
  {
    Name: 'tecnico-04',
    Role: 'technician',
    Disabled: true,
    InviteUntil: '',
    LastAccess: stamp,
    MachineCount: 1,
  },
];
const machines: CollectorMachine[] = [
  ['PC-0001', 'admin-01', '2026-11-30T10:12:00-03:00'],
  ['PC-0002', 'tecnico-02', '2026-11-30T10:40:00-03:00'],
  ['NOTE-0003', 'tecnico-02', '2026-11-30T11:05:00-03:00'],
  ['PC-0004', 'tecnico-04', '2026-11-30T10:50:00-03:00'],
].map(([id, user, registered]) => ({
  ID: id,
  Name: id,
  User: user,
  RegisteredAt: registered,
  LastAccess: stamp,
  UserDisabled: user === 'tecnico-04',
  Current: id === 'PC-0001',
}));

export const collectorFixtureOperations = {
  CollectorServerIdentity: async () => ({
    Code: 'OK',
    Fingerprint: 'SHA256:Q2xhdWRlRXhlbXBsb0ZpbmdlcnByaW50MDAw',
    KeyType: 'ssh-ed25519',
    Registered: false,
  }),
  CollectorBeginInstall: async () => 'OK',
  CollectorInstallProgress: async () => {
    const failed =
      new URLSearchParams(location.search).get('scene') ===
      'collector-1b-failure';
    return {
      Step: failed ? 'vault' : 'package',
      Code: failed ? 'INSTALL_FAILED' : '',
      Running: !failed,
      RolledBack: failed,
      Percent: 46,
      ElapsedMS: 2300,
    };
  },
  CollectorPreviewInvite: async () => ({
    Code: 'OK',
    Text: 'convite sintético',
    Company: 'Empresa-0001',
    Host: '192.0.2.10',
    Port: 22,
    Fingerprint: 'SHA256:Q2xhdWRlRXhlbXBsb0ZpbmdlcnByaW50MDAw',
    User: 'tecnico-05',
    Expires: '2026-12-01T10:15:00Z',
  }),
  CollectorUsers: async () => ({ code: 'OK', data: { users, machines } }),
  CollectorHealth: async () => ({ code: 'OK', health: collectorHealthFixture }),
  CollectorInvite: async () => ({
    code: 'OK',
    data: {
      invite:
        'InfraNet · convite\nEmpresa-0001 · 192.0.2.10:22\nSHA256:Q2xhdWRlRXhlbXBsb0ZpbmdlcnByaW50MDAw\ntecnico-05 · XXXX-XXXX-XXXX',
      invite_until: '2026-12-01T10:15:00-03:00',
    },
  }),
};

const eventRows = [
  {
    device_id: 'CCR-CENTRO',
    device: 'CCR-CENTRO',
    kind: 'TERMINAL_ACTIVITY',
    subject: 'admin-01 · PC-0001',
    started_at: '2026-11-30T13:10:00-03:00',
    ended_at: '2026-11-30T13:10:00-03:00',
    before: '',
    after: 'Terminal aberto',
    reason: '',
    source: 'terminal',
  },
  {
    device_id: 'AP-NORTE',
    device: 'AP-NORTE',
    kind: 'LIVE_READ_REQUEST',
    subject: 'tecnico-02 · PC-0002',
    started_at: '2026-11-30T13:08:00-03:00',
    ended_at: '2026-11-30T13:08:00-03:00',
    before: '',
    after: 'Leitura ao vivo solicitada',
    reason: '',
    source: 'collector',
  },
];

export function collectorEvents(scene: string, epoch: number) {
  let rows = scene === 'collector-events' ? eventRows : [];
  if (scene === 'collector-health-event') rows = readFailingEventRows;
  return {
    rows,
    total: rows.length,
    more: false,
    at: new Date(epoch - 12000).toISOString(),
    devices: [],
  };
}
