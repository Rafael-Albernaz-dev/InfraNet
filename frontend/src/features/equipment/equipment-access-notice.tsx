import { Button } from '../../shared/ui/Button';
import { StateNotice } from '../../shared/ui/StateNotice';
import type { Credential, Device } from './equipment-api';
import {
  equipmentAccessFailure,
  equipmentDisplayState,
  noAccessLabel,
  noAccessState,
} from './equipment-access-state';
import { formatDate } from './network-format';
import './equipment-access-state.css';

export function EquipmentAccessNotice({
  device,
  credentials,
  locked,
  now,
  edit,
  openAccess,
}: {
  device: Device;
  credentials: Credential[];
  locked: boolean;
  now: number;
  edit: () => void;
  openAccess: () => void;
}) {
  const failure = equipmentAccessFailure(device);
  if (!failure || equipmentDisplayState(device, now) !== noAccessState)
    return null;
  const keyChanged = failure.code === 'TRUST_CHANGED';
  const alias = credentials.find((c) => c.id === device.credential_id)?.alias;
  return (
    <StateNotice>
      <span className="st-aviso">{noAccessLabel}</span>
      {device.cpe_login
        ? ': a sessão está online, mas o equipamento '
        : ': o equipamento responde ao ping, mas '}
      {keyChanged ? (
        'apresentou uma chave SSH diferente da guardada. O app não entra até você conferir'
      ) : (
        <>
          recusou o login{' '}
          {alias && (
            <>
              com a credencial <b>{alias}</b>{' '}
            </>
          )}
          ({failure.cause})
        </>
      )}
      . {failure.at && <>Última tentativa {formatDate(failure.at)}. </>}
      Os dados mostrados são da última leitura válida.{' '}
      <Button
        disabled={!keyChanged && locked}
        onClick={keyChanged ? openAccess : edit}
      >
        {keyChanged ? 'Conferir chave' : 'Editar credencial'}
      </Button>
    </StateNotice>
  );
}
