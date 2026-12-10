import {
  RadioCodes,
  RadioFamilies,
  RadioRoles,
} from '../equipment/radio-contract';
import type { RadioEquipmentState } from './radio-equipment-state';

export function isAPStationMode(state: RadioEquipmentState): boolean {
  if (state.device.role !== RadioRoles.ap) return false;
  const code = state.radio.view?.ap_code;
  if (code === RadioCodes.AP_REGISTRATION_STATION_MODE) return true;
  if (code === RadioCodes.UNSUPPORTED) return false;
  const reading = state.reading;
  return (
    reading?.family === RadioFamilies.routerOSWirelessV6 &&
    reading.compatible &&
    reading.perspective === 'CPE'
  );
}
