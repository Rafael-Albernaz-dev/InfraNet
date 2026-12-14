import { sessionLinkFixture } from './session-link-fixture';

const north = { ap_id: 'AP-NORTE', name: 'AP-NORTE', signal: '-71 dBm' };
const south = { ap_id: 'AP-SUL', name: 'AP-SUL', signal: '-79 dBm' };

export function enlaceFixtureOperations(result: (data: object) => unknown) {
  const params = new URLSearchParams(location.search);
  const scene = params.get('scene') || '';
  const newScene =
    scene === 'sessao-enlace-rev11' || scene === 'ficha-ap-norte-cliente-rev11';
  const phase = params.get('enlace') || (newScene ? 'suggested' : 'ready');
  const rev1215 = /^r1215-(17|18)-/.test(scene);
  const binding = {
    concentrator_id: 'CCR-CENTRO',
    interface: 'vlan1005-p05',
    concentrator_name: 'CCR-CENTRO',
    service: 'service14',
    ap_ids: ['AP-NORTE'],
  };
  return {
    ...interfaceAPOperations(result, scene, phase, binding),
    ConfirmEnlaceAP: async () => result({}),
    GetEnlace: async () =>
      result({
        enlace: {
          state: phase,
          stage: 3,
          interface: 'vlan1005-p05',
          login: newScene ? 'cliente-0016' : 'cliente-0001',
          mac: newScene ? '02:00:5E:00:00:16' : undefined,
          address: enlaceAddress(newScene, rev1215),
          station: capturedStation(newScene, rev1215),
          station_signal:
            rev1215 || scene === 'sessao-enlace-rev11'
              ? {
                  rx: rev1215 ? -58 : -71,
                  seen: true,
                  at: new Date(Date.now()).toISOString(),
                }
              : undefined,
          station_observed_at: rev1215
            ? new Date(Date.now() - 120_000).toISOString()
            : undefined,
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

function enlaceAddress(newScene: boolean, rev1215: boolean) {
  if (rev1215) return '198.51.100.10';
  return newScene ? '198.51.100.25' : '192.0.2.201';
}

function capturedStation(newScene: boolean, rev1215: boolean) {
  if (rev1215)
    return {
      ...stationEvidence(),
      metrics: [{ name: 'ccq_tx', value: 92, unit: '%' }],
    };
  return newScene ? stationEvidence() : undefined;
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

function interfaceAPOperations(
  result: (data: object) => unknown,
  scene: string,
  phase: string,
  binding: { concentrator_id: string; interface: string; ap_ids: string[] },
) {
  const apLinkScene = scene.startsWith('ficha-ap-sul-r1212-');
  const suggestion = apLinkScene
    ? {
        'CCR-CENTRO|vlan1005-p05': {
          ap_id: south.ap_id,
          name: south.name,
          count: 6,
        },
      }
    : undefined;
  return {
    GetInterfaceAPs: async () =>
      result({
        interface_aps: phase === 'unlinked' ? [] : [binding],
        vlan_suggestions: suggestion,
      }),
    SetInterfaceAPs: async (
      _profile: string,
      _activation: string,
      input: { map_move?: { append?: boolean; ap_id: string } },
    ) => {
      const move = input.map_move;
      if (apLinkScene && move?.append && !binding.ap_ids.includes(move.ap_id))
        binding.ap_ids = [...binding.ap_ids, move.ap_id];
      return result({ interface_aps: [binding], vlan_suggestions: suggestion });
    },
  };
}
