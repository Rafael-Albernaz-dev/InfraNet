import { sessionLinkFixture } from './session-link-fixture';

const north = { ap_id: 'AP-NORTE', name: 'AP-NORTE', signal: '-71 dBm' };
const south = { ap_id: 'AP-SUL', name: 'AP-SUL', signal: '-79 dBm' };

export function enlaceFixtureOperations(result: (data: object) => unknown) {
  const params = new URLSearchParams(location.search);
  const scene = params.get('scene') || '';
  const newScene =
    scene === 'sessao-enlace-rev11' || scene === 'ficha-ap-norte-cliente-rev11';
  const phase = params.get('enlace') || (newScene ? 'suggested' : 'ready');
  const binding = {
    concentrator_id: 'CCR-CENTRO',
    interface: 'vlan1005-p05',
    concentrator_name: 'CCR-CENTRO',
    service: 'service14',
    ap_ids: ['AP-NORTE'],
  };
  return {
    GetInterfaceAPs: async () =>
      result({ interface_aps: phase === 'unlinked' ? [] : [binding] }),
    SetInterfaceAPs: async () => result({ interface_aps: [binding] }),
    ConfirmEnlaceAP: async () => result({}),
    GetEnlace: async () =>
      result({
        enlace: {
          state: phase,
          stage: 3,
          interface: 'vlan1005-p05',
          login: newScene ? 'cliente-0016' : 'cliente-0001',
          mac: newScene ? '02:00:5E:00:00:16' : undefined,
          address: newScene ? '198.51.100.25' : '192.0.2.201',
          station: newScene ? stationEvidence() : undefined,
          ap_ids: binding.ap_ids,
          link:
            phase === 'ready'
              ? sessionLinkFixture(Date.parse('2026-11-04T12:00:00Z'))
              : undefined,
          choices: fixtureChoices(phase, newScene),
        },
      }),
  };
}

function fixtureChoices(phase: string, single: boolean) {
  if (single) return [north];
  return phase === 'two' ? [north, south] : undefined;
}

function stationEvidence() {
  return {
    mac: '02:00:5E:00:00:16',
    metrics: [
      { name: 'signal', value: -71, unit: 'dBm' },
      { name: 'ccq_tx', value: 71, unit: '%' },
      { name: 'rate_tx', value: 52, unit: 'Mbps' },
      { name: 'rate_rx', value: 39, unit: 'Mbps' },
    ],
  };
}
