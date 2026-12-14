import type {
  RadioClient,
  RadioMetric,
} from '../src/features/equipment/radio-api';

type Metric = (name: string, value: number, unit: string) => RadioMetric;

const stations = [
  ['0001', '01', '0001', -58, 92, 130, 117, '2 d 3 h', '10'],
  ['0004', '04', '0002', -63, 86, 86, 78, '2 d 3 h', '13'],
  ['0008', '08', '0004', -61, 88, 117, 104, '5 h 12 min', '17'],
  ['0011', '11', '0005', -61, 89, 130, 117, '5 h 12 min', '20'],
  ['0012', '06', '0006', -64, 84, 86, 78, '11 d 0 h', '21'],
  ['0015', '15', '', -66, 80, 65, 58, '11 d 0 h', '24'],
  ['0016', '16', '', -71, 71, 52, 39, '2 d 3 h', '25'],
  ['0017', '17', '', -59, 93, 144, 130, '5 h 12 min', '26'],
  ['', 'A9', '', -74, 66, 39, 26, '40 min', ''],
] as const;

export function apRegistrationFixture(
  metric: Metric,
  scene?: string,
): RadioClient[] {
  const rows = stations.map(
    ([id, mac, cpe, signal, ccq, tx, rx, uptime, ip]) => {
      const address = ip ? `198.51.100.${ip}` : undefined;
      return {
        cpe_id: cpe ? `CPE-${cpe}` : undefined,
        creating: id === '0015',
        creating_stage: id === '0015' ? 2 : undefined,
        login: id ? `cliente-${id}` : undefined,
        name: id ? `LiteBeam-${id}` : '',
        mac: `02:00:5E:00:00:${mac}`,
        interface: 'wlan1',
        bssid: '02:00:5E:00:10:01',
        wireless_uptime: uptime,
        last_ip: address,
        session: id
          ? {
              concentrator_id: 'CCR-CENTRO',
              observation_id: 'observation',
              row_id: `row-${Number(id) - 1}`,
              client: `Cliente ${id}`,
              address,
            }
          : undefined,
        metrics: [
          metric('signal', signal, 'dBm'),
          ...(cpe ? [metric('remote_signal', signal + 4, 'dBm')] : []),
          metric('ccq_tx', ccq, '%'),
          metric('rate_tx', tx, 'Mbps'),
          metric('rate_rx', rx, 'Mbps'),
          ...apClientExtraMetrics(id, metric),
        ],
      };
    },
  );
  if (scene === 'r1215-13-ap-resumo' || scene === 'r1215-14-ap-desconexoes') {
    const extra: RadioClient[] = Array.from({ length: 9 }, (_, i) => ({
      name: ['LiteBeam-0007', 'NanoStation-0030'][i] || '',
      login: i === 0 ? 'cliente-0007' : undefined,
      mac: `02:00:5E:00:00:${['07', '30', '31', '33', '34', '35', '36', '37', '38'][i]}`,
      interface: 'wlan1',
      bssid: '02:00:5E:00:10:01',
      metrics: [metric('signal', -60, 'dBm'), metric('ccq_tx', 93, '%')],
      session:
        i === 0
          ? {
              concentrator_id: 'CCR-CENTRO',
              observation_id: 'observation',
              row_id: 'row-6',
              client: 'Cliente 0007',
            }
          : undefined,
    }));
    return [...rows, ...extra];
  }
  return rows;
}

function apClientExtraMetrics(id: string, metric: Metric) {
  if (id !== '0015') return [];
  return [
    metric('chain0', -67, 'dBm'),
    metric('chain1', -69, 'dBm'),
    ...(new URLSearchParams(location.search).get('scene') === 'r1212-03'
      ? []
      : [metric('remote_signal', -68, 'dBm')]),
    metric('snr', 34, 'dB'),
    metric('distance', 2.1, 'km'),
  ];
}
