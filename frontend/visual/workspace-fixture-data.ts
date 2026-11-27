import { RadioRoles } from '../src/features/equipment/radio-contract';

export const trashedFixtureDevices = [
  {
    id: 'trash-1',
    name: 'AP-SUL',
    address: '192.0.2.21',
    port: 22,
    role: RadioRoles.ap,
    revision: 3,
    active: true,
    trashed_at: '2026-11-19T20:10:00Z',
  },
  {
    id: 'trash-2',
    name: 'AP-ANTIGO',
    address: '192.0.2.90',
    port: 22,
    role: RadioRoles.ap,
    revision: 1,
    active: true,
    trashed_at: '2026-11-12T10:40:00Z',
  },
];
