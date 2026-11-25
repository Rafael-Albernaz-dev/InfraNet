import { EquipmentStateLabel } from '../equipment/equipment-state-label';
import { SummaryValues } from '../equipment/equipment-summary-common';
import type { Device } from '../equipment/equipment-api';
import type { RadioReading } from '../equipment/radio-api';
import { RadioFamilies } from '../equipment/radio-contract';
import { formatRouterDuration } from '../equipment/network-format';
import type { ReadingUpdateStatus } from '../equipment/reading-update-state';
import { radioReadingSource } from './radio-reading-source';
import { FieldValue } from '../../shared/format/field-value';

const missingValue = 'Não informado nesta leitura';
const families: Record<string, string> = {
  [RadioFamilies.airOSV6]: 'airOS 6',
  [RadioFamilies.intelbrasWOM]: 'Intelbras WOM',
  [RadioFamilies.routerOSWirelessV6]: 'RouterOS 6',
};
const networkModes: Record<string, string> = {
  router: 'Router · a CPE disca o PPPoE',
  bridge: 'Bridge · o roteador do cliente disca o PPPoE',
};

function radioIdentityRows(
  reading?: RadioReading,
): [string, React.ReactNode][] {
  const modelAndFirmware = [reading?.model, reading?.version]
    .filter(Boolean)
    .join(' · ');
  return [
    [
      'Modelo',
      <span className="technical-detail">
        <FieldValue value={modelAndFirmware} />
      </span>,
    ],
    ['Família', families[reading?.family ?? ''] || missingValue],
    [
      'Modo de rede',
      <FieldValue value={networkModes[reading?.network_mode ?? '']} />,
    ],
    ['Modo sem fio', reading?.mode || missingValue],
    ['MAC WLAN', reading?.wireless_mac || missingValue],
    ['Ligado há', formatRouterDuration(reading?.device_uptime)],
  ];
}

function cpeOrigin(device: Device): [string, string][] {
  const association = device.cpe_login;
  if (!association) return [];
  if (association.origin === 'enlace')
    return [['Origem', 'Criada pelo Enlace']];
  if (association.origin === 'mac')
    return [['Origem', 'Vinculada pelo Enlace']];
  return [];
}

export function RadioCPEIdentification({
  device,
  reading,
  age,
  status,
  source: blockSource,
}: {
  device: Device;
  reading?: RadioReading;
  age?: string;
  status?: ReadingUpdateStatus;
  source?: string;
}) {
  const source = reading ? radioReadingSource(reading) : undefined;
  return (
    <SummaryValues
      title="Identificação"
      source={blockSource ?? source ?? 'cadastro local'}
      age={age}
      status={status}
      rows={[
        ['Nome', device.name],
        ...radioIdentityRows(reading),
        ['Estado', <EquipmentStateLabel device={device} />],
        ['IP de gerência', device.address],
        ['Lida por', source ?? missingValue],
        ...cpeOrigin(device),
      ]}
    />
  );
}
