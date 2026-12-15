import type { RadioEquipmentState } from './radio-equipment-state';
import { RadioCodes } from '../equipment/radio-contract';
import { radioMessage } from './radio-messages';
import { formatDate } from '../equipment/network-format';

export function equipmentRadioError(
  state: RadioEquipmentState,
  savedAt = state.reading?.observed_at,
) {
  const { radio, currentDevice } = state;
  const code = radio.view?.job?.code;
  let problem = radio.error;
  if (state.credentialRefused) {
    problem = radioMessage(RadioCodes.REMOTE_AUTH_FAILED);
  } else if (code === 'PARTIAL') {
    problem = 'A leitura do rádio ficou incompleta.';
  }
  const messages = [problem];
  if (savedAt && Number.isFinite(Date.parse(savedAt))) {
    messages.push(`Mostrando a leitura salva em ${formatDate(savedAt)}.`);
  }
  const ping = currentDevice.pulse;
  if (
    ping?.latency_ms != null &&
    Number.isFinite(Date.parse(ping.last_reply))
  ) {
    messages.push(`Última resposta ao ping em ${formatDate(ping.last_reply)}.`);
  }
  return messages.filter(Boolean).join(' ');
}

export function equipmentRadioTechnical(state: RadioEquipmentState) {
  const { view } = state.radio;
  const code = view?.job?.code;
  const reason = view?.failure?.reason;
  return (
    [code === 'OK' ? '' : code, reason].filter(Boolean).join(' · ') ||
    'Falha na atualização'
  );
}

export function radioServiceFailure({ radio }: RadioEquipmentState) {
  return [
    'DEADLINE_EXCEEDED',
    'COLLECTOR_UNAVAILABLE',
    'COLLECTOR_RELAY_LIMIT',
    'BUSY',
  ].some((code) => radio.error === radioMessage(code));
}
