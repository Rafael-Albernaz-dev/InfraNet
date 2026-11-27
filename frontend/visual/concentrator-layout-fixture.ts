const at = '2026-11-04T11:59:59Z';

function projected(kind: string, fields: Record<string, string>) {
  return {
    kind,
    concentrator: { fields },
    uptime: { known: false, min: 0, max: 0 },
  };
}

const inventoryRows = {
  'conc-address-lists': [
    projected('address-lists', {
      name: 'BLOQUEADOS',
      count: '2',
      dynamic: '1',
      timed: '1',
    }),
    projected('address-lists', {
      name: 'LIBERADOS',
      count: '7',
      dynamic: '0',
      timed: '0',
    }),
  ],
  'conc-address-list-page': [
    projected('address-page', { total: '2', limit: '25' }),
    projected('address-list', {
      address: '192.0.2.101',
      login: 'cliente-0007',
      dynamic: 'yes',
      timeout: '10m',
      comment: 'Teste de acesso',
    }),
    projected('address-list', {
      address: '198.51.100.3',
      dynamic: 'no',
      comment: 'Entrada estática',
    }),
  ],
  'conc-health': [
    projected('health-v7', { name: 'cpu-temperature', value: '52', type: 'C' }),
    projected('health-v7', {
      name: 'switch-temperature',
      value: '42',
      type: 'C',
    }),
    projected('health-v7', { name: 'fan1-speed', value: '3950', type: 'RPM' }),
    projected('health-v7', { name: 'fan2-speed', value: '3990', type: 'RPM' }),
    projected('health-v7', { name: 'fan3-speed', value: '0', type: 'RPM' }),
    projected('health-v7', { name: 'fan4-speed', value: '3940', type: 'RPM' }),
    projected('health-v7', { name: 'psu1-state', value: 'ok' }),
    projected('health-v7', { name: 'psu2-state', value: 'fail' }),
  ],
  'conc-history': [
    projected('history', {
      time: '04/11 08:53',
      action: 'interface changed',
      by: 'operador-1',
      policy: 'write',
      undoable: 'yes',
    }),
    projected('history', {
      time: '04/11 08:50',
      action: 'firewall filter rule changed',
      by: 'operador-2',
      policy: 'write',
      undoable: 'no',
    }),
  ],
};

export function concentratorLayoutRead(scope: string) {
  const rows = inventoryRows[scope as keyof typeof inventoryRows];
  return (
    rows && {
      scope,
      rows,
      started_at: at,
      ended_at: at,
      remote_version: '7.18',
      duration_ns: 0,
    }
  );
}
