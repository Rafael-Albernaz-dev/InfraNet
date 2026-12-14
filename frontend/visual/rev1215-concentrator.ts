import type { PPRow } from '../src/platform/wails/pppoe-types';

const row = (kind: string, fields: Record<string, string>) => ({
  kind,
  concentrator: { fields },
});

export function rev1215ConcentratorRows(scope: string) {
  if (scope === 'conc-summary')
    return [
      row('summary', {
        cpu: '8',
        'free-memory': '316753920',
        'total-memory': '536870912',
        latency: '2',
        loss: '0',
      }),
      row('health-v7', { name: 'temperature', value: '38 C' }),
      row('health-v7', { name: 'voltage', value: '26.2 V' }),
    ];
  if (scope !== 'conc-pools') return undefined;
  const pools = [
    ['pool-cgnat', '62', '61'],
    ['pool-cgnat-2', '14', '3'],
    ['pool-reserva', '254', '0'],
    ['bloqueados', '1022', '2'],
  ];
  return pools.flatMap(([name, size, count]) => [
    row('ipv4-pools', { name, size }),
    row('ipv4-used', { name, count }),
  ]);
}

export function rev1215ConcentratorCatalog(
  result: (value: object) => unknown,
  session?: PPRow,
) {
  return {
    GetPPPSummary: async () =>
      result({
        summary: {
          wallet: 62,
          online: 52,
          offline: 8,
          never_seen: 2,
          blocked: 2,
          drops_today: 5,
          plans: 3,
          servers: 2,
          invalid_servers: 0,
          falling_servers: 0,
          unlinked_servers: 0,
        },
      }),
    ListPPP: async (
      _p: string,
      _a: string,
      _d: string,
      query: { screen: string },
    ) =>
      result({
        entries:
          query.screen === 'servers'
            ? [
                {
                  ap_devices: {
                    'AP-NORTE': 'AP-NORTE',
                    'mikrotik-90': 'MikroTik (192.0.2.90)',
                  },
                },
              ]
            : Array.from({ length: 7 }, (_, i) => ({
                session: { ...session, linked_device_name: `CPE-000${i + 1}` },
              })),
        next_cursor: '',
      }),
  };
}
