import type { Device } from './equipment-api';
import {
  equipmentAccessFailure,
  equipmentDisplayState,
  noAccessLabel,
  noAccessState,
  searchingLabel,
  searchingState,
} from './equipment-access-state';
import './equipment-access-state.css';

const colors: Record<string, string> = {
  ONLINE: 'st-on',
  OFFLINE: 'st-off',
};

export function EquipmentStateLabel({
  device,
  now,
  title,
  empty = 'Não informado nesta leitura',
}: {
  device: Device;
  now?: number;
  title?: string;
  empty?: string;
}) {
  const state = equipmentDisplayState(device, now);
  if (state === searchingState)
    return (
      <span className="st-aviso" title={title}>
        {searchingLabel}
      </span>
    );
  if (state === noAccessState) {
    return (
      <>
        <span className="st-aviso" title={title}>
          {noAccessLabel}
        </span>{' '}
        <small className="muted">
          · {equipmentAccessFailure(device)?.cause}
        </small>
      </>
    );
  }
  return (
    <span
      className={colors[state]}
      title={
        title ?? (!state && empty === '—' ? 'Estado indisponível' : undefined)
      }
    >
      {state || empty}
    </span>
  );
}
