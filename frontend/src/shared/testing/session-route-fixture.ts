import { vi } from 'vitest';
import {
  sessionAccount as account,
  sessionEnlace,
  sessionEquipment as equip,
  sessionRows as rows,
  sessionPP as pp,
} from './session-account-fixture';
import {
  access,
  deviceLogAPI,
  eventsAPI,
  equipmentAPI,
  pppoeAPI,
  pppoeReadAPI,
  pppoeDiagnosticAPI,
  radioAPI,
} from '../../platform/wails/presentation';
export function prepareSessionRoute() {
  vi.resetAllMocks();
  vi.mocked(deviceLogAPI.list).mockResolvedValue({
    code: 'OK',
    profile_id: 'company',
    activation_id: 'activation',
    data: { rows: [], total: 0 },
  });
  vi.mocked(eventsAPI.list).mockResolvedValue({
    code: 'OK',
    profile_id: 'company',
    activation_id: 'activation',
    data: { rows: [], total: 0 },
  });
  vi.mocked(radioAPI.enlace).mockResolvedValue(sessionEnlace);
  vi.mocked(access.status).mockResolvedValue(account());
  vi.mocked(access.selectCompany).mockImplementation(async (id) => account(id));
  vi.mocked(access.getBrand).mockResolvedValue(account());
  vi.mocked(equipmentAPI.list).mockResolvedValue(equip);
  vi.mocked(equipmentAPI.get).mockResolvedValue(equip);
  vi.mocked(equipmentAPI.credentials).mockResolvedValue(equip);
  vi.mocked(pppoeAPI.current).mockResolvedValue(
    pp({
      current: {
        observation_id: 'obs',
        count: 2,
        context_omitted: true,
        provenance: { ended_at: '2026-11-06T00:00:00Z' },
        quality: { status: 'complete' },
      },
      total: 2,
    }),
  );
  vi.mocked(pppoeAPI.references).mockResolvedValue(
    pp({ references: [], total: 0 }),
  );
  vi.mocked(pppoeAPI.list).mockImplementation(async (...args) =>
    pp({
      rows: args[5] ? [rows[1]] : [rows[0]],
      total: 51,
      next_cursor: args[5] ? '' : 'next',
    }),
  );
  vi.mocked(pppoeAPI.detail).mockImplementation(async (_p, _a, _d, _o, row) =>
    pp({ rows: rows.filter((r) => r.row_id === row), total: 1 }),
  );
  vi.mocked(pppoeReadAPI.cancel).mockResolvedValue(pp());
  vi.mocked(pppoeDiagnosticAPI.current).mockResolvedValue(pp());
  vi.mocked(pppoeDiagnosticAPI.list).mockResolvedValue(pp());
  vi.mocked(pppoeReadAPI.cancelOperation).mockResolvedValue(pp());
  vi.mocked(radioAPI.link).mockResolvedValue({
    code: 'OK',
    profile_id: 'company',
    activation_id: 'activation',
    data: { total: 0, more: false, next_offset: 0 },
  });
}
