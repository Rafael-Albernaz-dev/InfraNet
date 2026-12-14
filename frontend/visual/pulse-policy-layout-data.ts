import { RadioRoles } from '../src/features/equipment/radio-contract';
import type {
  Policy,
  PolicyCatalog,
  PolicyDevice,
  PolicyOption,
  PolicyRule,
  PolicySource,
} from '../src/platform/wails/pulse-policy';

const standard = { ping_seconds: 10, losses_to_offline: 3, read_seconds: 60 };
const panel = 'Região Norte › Torre Norte › Painel 04';
const from = (kind: PolicySource['kind'], id?: string): PolicySource => ({
  kind,
  id,
});
const sources = (
  ping = from('default'),
  losses = ping,
  read = from('default'),
) => ({
  ping_seconds: ping,
  losses_to_offline: losses,
  read_seconds: read,
});

function group(
  id: string,
  name: string,
  path: string,
  devices: number,
): PolicyOption {
  return {
    target: { group_id: id },
    name,
    path,
    devices,
    revision: 0,
    inherited: standard,
  };
}

const panelGroup = group('panel', 'Painel 04', panel, 8);
const south = group('south', 'Região Sul', 'Região Sul', 1);
const center = group('center', 'Região Centro', 'Região Centro', 4);

function rule(
  option: PolicyOption,
  policy: Policy,
  effective: Policy,
  inUse: number,
  altered: string,
): PolicyRule {
  return {
    ...option,
    revision: 1,
    in_use: inUse,
    effective,
    policy: {
      ...policy,
      revision: 1,
      altered_at: altered,
      altered_by: 'admin-01',
    },
  };
}

const panelPolicy = { ...standard, ping_seconds: 30, losses_to_offline: 5 };
const panelRule = rule(
  panelGroup,
  { ...panelPolicy, read_seconds: 0 },
  panelPolicy,
  7,
  '2026-12-13T10:12:00',
);
const southRule = rule(
  south,
  { ping_seconds: 20, losses_to_offline: 0, read_seconds: 120 },
  { ...standard, ping_seconds: 20, read_seconds: 120 },
  1,
  '2026-12-12T18:40:00',
);

function device(
  name: string,
  role: string,
  path: string,
  effective = standard,
  origin = sources(),
): PolicyDevice {
  return {
    id: name,
    name,
    role,
    group: path,
    effective,
    sources: origin,
    read_ssh: role === RadioRoles.ap || role === 'concentrator',
  };
}

const devices = [
  device('CCR-CENTRO', 'concentrator', 'Região Centro'),
  device('CCR-NORTE', 'concentrator', 'Região Norte'),
  device(
    'AP-NORTE',
    RadioRoles.ap,
    panel,
    panelPolicy,
    sources(from('group', 'panel')),
  ),
  device(
    'AP-SUL',
    RadioRoles.ap,
    'Região Sul › Torre Sul',
    southRule.effective,
    sources(from('group', 'south'), from('default'), from('group', 'south')),
  ),
  ...Array.from({ length: 7 }, (_, i) => {
    const name = `CPE-000${i + 1}`;
    return i === 5
      ? device(
          name,
          RadioRoles.cpe,
          panel,
          { ...standard, ping_seconds: 60, losses_to_offline: 10 },
          sources(from('device', name)),
        )
      : device(
          name,
          RadioRoles.cpe,
          panel,
          panelPolicy,
          sources(from('group', 'panel')),
        );
  }),
  device('PTP-0001', RadioRoles.ptp, 'Região Centro'),
  device('MikroTik (192.0.2.90)', RadioRoles.ap, 'Região Centro'),
  device('MikroTik (192.0.2.91)', RadioRoles.ptp, 'Região Centro'),
  device('SW-NORTE', 'switch', 'Região Norte › Torre Norte'),
  device('192.0.2.80', 'other', ''),
];

const deviceOptions = devices.map((entry) => ({
  target: { device_id: entry.id },
  name: entry.name,
  role: entry.role,
  devices: 1,
  inherited: entry.group === panel ? panelPolicy : standard,
  revision: entry.id === 'CPE-0006' ? 1 : 0,
}));

function pulseCatalog(time: number): PolicyCatalog {
  const own = rule(
    deviceOptions[9],
    { ping_seconds: 60, losses_to_offline: 10, read_seconds: 0 },
    { ...standard, ping_seconds: 60, losses_to_offline: 10 },
    1,
    '2026-12-13T10:15:00',
  );
  return {
    read_at: new Date(time - 4000).toISOString(),
    default: {
      own: { ...standard, revision: 0 },
      effective: standard,
      sources: sources(),
    },
    devices,
    rules: [panelRule, southRule, own],
    targets: [panelRule, southRule, center, ...deviceOptions],
  };
}

export function pulsePolicyFixtureOperations(
  result: (data: object) => object,
  time: number,
) {
  return {
    ListEquipmentPulsePolicies: async () =>
      result({ pulse_policies: pulseCatalog(time) }),
  };
}
