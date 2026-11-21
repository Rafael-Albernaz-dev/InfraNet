import { RadioCodes } from './radio-contract';
import { equipmentAccessFailure } from './equipment-access-state';
import { Select } from '../../shared/ui/Select';
import type { Credential, Device, DeviceInput } from './equipment-api';
import type { useFieldErrors } from '../access/equipment-draft';
export function ExistingCredentialSelect(props: {
  draft: DeviceInput;
  change: (values: Partial<DeviceInput>) => void;
  device?: Device;
  credentials: Credential[];
  attrs: ReturnType<typeof useFieldErrors>['attrs'];
  message: ReturnType<typeof useFieldErrors>['message'];
}) {
  const { draft, change, device, credentials, attrs, message } = props;
  return (
    <>
      <label className="field">
        Credencial de consulta
        <Select
          aria-label="Credencial de consulta"
          {...attrs('credential_id')}
          value={draft.credential_id}
          required={!device}
          onChange={(e) => change({ credential_id: e.target.value })}
        >
          <option value="">{device ? 'Não vinculada' : 'Selecione'}</option>
          {credentials.map((c) => (
            <option key={c.id} value={c.id}>
              {c.alias} · {c.user}
            </option>
          ))}
        </Select>
        {message('credential_id')}
      </label>
      {device &&
        draft.credential_id === device.credential_id &&
        equipmentAccessFailure(device)?.code ===
          RadioCodes.REMOTE_AUTH_FAILED && (
          <p className="muted">
            O equipamento recusou a credencial atual. Selecione outra.
          </p>
        )}
      {!device && <p className="muted">Somente credenciais desta empresa.</p>}
    </>
  );
}
