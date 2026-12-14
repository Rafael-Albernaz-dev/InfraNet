import { apRegistrationFixture } from './ap-registration-fixture';
import {
  RadioRoles,
  RadioFamilies,
  RadioTransports,
} from '../src/features/equipment/radio-contract';
import type { Device } from '../src/features/equipment/equipment-api';
import type { RadioMetric } from '../src/features/equipment/radio-api';

function wirelessProtocol(capture?: string) {
  return capture === 'r1215-15-ap-radio-2-colunas' ? 'nv2' : undefined;
}

function fixtureRadioInterface(
  capture: string,
  metric: (name: string, value: number, unit: string) => RadioMetric,
) {
  const configScene = capture === 'r1215-15-ap-radio-2-colunas';
  return {
    name: 'wlan1',
    ssid: 'ssid-0001',
    bssid: '02:00:5E:00:00:01',
    band: configScene ? '5 GHz (a/n)' : '5GHz',
    configured_width: '20 MHz',
    channel: '5800 MHz',
    clients: 2,
    metrics: [metric('noise', -100, 'dBm')],
    power_metrics: configScene ? [metric('power_6Mbps', 20, 'dBm')] : undefined,
  };
}

function capturedRadioFields(
  device: Device,
  capture: string,
  metric: (name: string, value: number, unit: string) => RadioMetric,
) {
  if (!capture.startsWith('r1215-')) return { device_name: 'id-genérico' };
  const ap = device.role === RadioRoles.ap;
  return {
    device_name: device.result?.identity || device.name,
    metrics: [
      metric('cpu', ap ? 14 : 5, '%'),
      metric('memory', ap ? 33 : 28, '%'),
      metric('temperature', ap ? 45 : 41, '°C'),
      metric('voltage', 24, 'V'),
      metric('signal', -58, 'dBm'),
      metric('snr', 42, 'dB'),
      metric('noise', -100, 'dBm'),
      metric('ccq', 92, '%'),
      metric('distance', 1.8, 'km'),
      metric('rate_tx', 117, 'Mbps'),
      metric('rate_rx', 130, 'Mbps'),
    ],
  };
}

export function createRadioLayoutReading(
  devices: Device[],
  time: number,
  scene: string,
  capture: string,
) {
  const apScene = scene.startsWith('ficha-ap-norte');
  const stationScene = scene === 'ap-modo-estacao';
  const apObservedAt = new Date(
    time - (apScene ? 48000 : 240000),
  ).toISOString();
  prepareAPConcentratorFixture(devices, time, scene);
  const metric = (name: string, value: number, unit: string) => ({
    name,
    value,
    unit,
    direction: 'local',
    perspective: 'AP',
    device_id: 'visual',
    interface: 'wlan1',
    observed_at: new Date(time - 240000).toISOString(),
    quality: 'complete',
  });
  return function radioReading(deviceId: string) {
    const device = devices.find((d) => d.id === deviceId)!;
    return {
      id: 'radio-' + deviceId,
      device_id: deviceId,
      family: RadioFamilies.routerOSWirelessV6,
      revision: 1,
      credential_revision: 1,
      perspective:
        device.role === RadioRoles.cpe || stationScene ? 'CPE' : 'AP',
      ap_bssid: stationScene ? '02:00:5E:00:10:09' : undefined,
      mode: 'ap-bridge',
      wireless_protocol: wirelessProtocol(capture),
      version: device.result?.version,
      model: fixtureRadioModel(device),
      observed_at:
        device.role === RadioRoles.ap
          ? apObservedAt
          : device.result?.observed_at,
      compatible: true,
      connection: RadioTransports.ssh,
      seconds: 1,
      device_uptime: device.result?.uptime,
      had_clients: false,
      metrics: [
        metric(
          'cpu',
          Number(
            device.result?.cpu_percent ??
              (device.role === RadioRoles.ap ? 14 : undefined),
          ),
          '%',
        ),
        metric('voltage', 24, 'V'),
        ...(device.role === RadioRoles.cpe
          ? [metric('temperature', 41, '°C')]
          : []),
        metric('signal', -58, 'dBm'),
        metric('snr', 42, 'dB'),
        metric('noise', -100, 'dBm'),
        metric('ccq', 92, '%'),
        ...(device.role === RadioRoles.cpe
          ? [metric('rate_tx', 117, 'Mbps'), metric('rate_rx', 130, 'Mbps')]
          : []),
      ],
      interfaces: [fixtureRadioInterface(capture, metric)],
      clients: apScene
        ? apRegistrationFixture(metric, capture)
        : [0, 1].map((i) => ({
            cpe_id: i === 0 ? 'CPE-0001' : undefined,
            name: `CPE-000${i + 1}`,
            mac: `02:00:5E:00:00:0${i + 1}`,
            interface: 'wlan1',
            bssid: '02:00:5E:00:00:01',
            metrics: [
              metric('signal', i ? -66 : -58, 'dBm'),
              metric('ccq', i ? 80 : 92, '%'),
              metric('occupancy', i ? 9 : 18, '%'),
              metric('rate_tx', i ? 65 : 130, 'Mbps'),
              metric('rate_rx', i ? 58 : 117, 'Mbps'),
            ],
          })),
      ...capturedRadioFields(device, capture, metric),
    };
  };
}

function prepareAPConcentratorFixture(
  devices: Device[],
  time: number,
  scene: string,
) {
  if (!scene.startsWith('ficha-ap-sul-r1212-')) return;
  const ap = devices.find((d) => d.id === 'AP-SUL');
  if (ap?.result) {
    ap.active = true;
    ap.group_path = 'Região Sul › Torre Sul';
    ap.result.identity = ap.name;
    ap.result.board = 'RB912UAG';
    ap.result.observed_at = new Date(time - 9 * 3600000).toISOString();
    ap.pulse = {
      state: 'OFFLINE',
      checked_at: new Date(time).toISOString(),
    } as Device['pulse'];
  }
  const conc = devices.find((d) => d.id === 'CCR-CENTRO');
  if (conc)
    conc.pulse = {
      state: 'ONLINE',
      checked_at: new Date(time).toISOString(),
    } as Device['pulse'];
}

function fixtureRadioModel(device: Device) {
  return device.result?.board || 'Modelo-X';
}
