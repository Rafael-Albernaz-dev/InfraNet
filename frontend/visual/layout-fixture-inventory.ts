import type { Device } from '../src/features/equipment/equipment-api';
import { RadioCodes } from '../src/features/equipment/radio-contract';
import { base5Scenes } from './layout-fixture-data';
import { prepareBase5Devices } from './inventory-layout-fixture';
import { rev1215Inventory } from './rev1215-inventory';
import { overviewInventory } from './rev1215-overview-fixture';

export function layoutFixtureInventory(
  devices: Device[],
  scene: string,
  requestedScene: string,
  time: number,
) {
  if (scene === 'visao') return overviewInventory();
  if (/^r1215-(02|03|08|09|1[0-7])-/.test(requestedScene))
    return rev1215Inventory(time).map((device) => withRecordedReboot(device));
  if (base5Scenes.has(scene)) prepareBase5Devices(devices, scene, time);
  if (scene.startsWith('ficha-ap-norte')) prepareAPInventory(devices, time);
  return devices;
}

function withRecordedReboot(device: Device) {
  const boots: Record<string, string> = {
    'CCR-CENTRO': '2026-10-31T03:12:00-03:00',
    'AP-NORTE': '2026-10-13T11:02:00-03:00',
    'CPE-0001': '2026-11-08T21:15:00-03:00',
  };
  return { ...device, last_reboot: boots[device.id] };
}

function prepareAPInventory(devices: Device[], time: number) {
  const ap = devices.find((d) => d.id === 'AP-NORTE');
  if (ap?.result) {
    ap.group_path = 'Região Norte › Torre Norte › Painel 04';
    ap.result.observed_at = new Date(time - 48000).toISOString();
    ap.pulse = {
      state: 'ONLINE',
      checked_at: new Date(time - 48000).toISOString(),
    } as Device['pulse'];
  }

  const cpe = devices.find((d) => d.id === 'CPE-0001');
  if (cpe)
    devices.push({
      ...cpe,
      id: 'CPE-0004',
      name: 'CPE-0004',
      address: '192.0.2.104',
      last_attempt: {
        code: RadioCodes.REMOTE_AUTH_FAILED,
        at: new Date(time).toISOString(),
        device_revision: cpe.revision,
      } as Device['last_attempt'],
    });
}
