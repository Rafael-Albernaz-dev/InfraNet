import { Button } from '../../shared/ui/Button';
import { StateNotice } from '../../shared/ui/StateNotice';
import type { Credential, Device } from './equipment-api';
import {
  cpeIdentityMismatchLabel,
  equipmentAccessFailure,
  equipmentDisplayState,
  noAccessLabel,
  noAccessState,
  searchingState,
  searchingLabel,
} from './equipment-access-state';
import { formatDate } from './network-format';
import { RadioRoles } from './radio-contract';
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
  const state = equipmentDisplayState(device, now);
  if (state === searchingState) return <CPESearchingNotice device={device} />;
  const failure = equipmentAccessFailure(device);
  if (!failure || state !== noAccessState) return null;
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
      {!keyChanged && device.role === RadioRoles.cpe && device.cpe_login && (
        <>Nova tentativa sozinha a cada 10 min. </>
      )}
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

function CPESearchingNotice({ device }: { device: Device }) {
  return (
    <StateNotice>
      <span className="st-aviso">{searchingLabel}</span>. O IP {device.address}{' '}
      apresentou uma identidade diferente ({cpeIdentityMismatchLabel(device)}).
      O app procura esta CPE pelo login <b>{device.cpe_login?.login}</b> nos
      concentradores.
    </StateNotice>
  );
}
