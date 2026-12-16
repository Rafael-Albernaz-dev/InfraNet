import {
  readingUpdateState,
  type ReadingUpdateStatus,
} from './reading-update-state';
import type { ReactNode } from 'react';
import type { Device } from './equipment-api';
import { formatDate } from './network-format';
import { DataBlock } from '../../shared/ui/DataBlock';
import { KeyValues } from '../../shared/ui/KeyValues';
import { Button } from '../../shared/ui/Button';

export function EquipmentIdentityValue({
  device,
  identity,
}: {
  device: Device;
  identity?: string;
}) {
  const recorded = identity || device.identity;
  if (!recorded) return device.name;
  return (
    <>
      {recorded} <small className="muted">· identidade</small>
    </>
  );
}
export function SummaryAccess({
  device,
  credential,
  edit,
}: {
  device: Device;
  credential?: string;
  edit?: () => void;
}) {
  const accepted = device.trust_acceptance?.accepted_at;
  return (
    <DataBlock
      title="Acesso"
      source="cadastro local"
      actions={edit && <Button onClick={edit}>Editar acesso</Button>}
      data={{
        state: 'ready',
        content: (
          <KeyValues
            rows={[
              ['Porta SSH', String(device.port)],
              [
                'Credencial',
                credential ||
                  (device.credential_id ? 'Acesso salvo' : 'Sem credencial'),
              ],
              [
                'Chave SSH',
                device.fingerprint
                  ? 'Guardada sozinha' +
                    (accepted ? ' · ' + formatDate(accepted) : '')
                  : 'Ainda sem chave guardada',
              ],
            ]}
          />
        ),
      }}
    />
  );
}
export function SummaryPending({
  title,
  slice,
}: {
  title: string;
  slice: string;
}) {
  return (
    <DataBlock
      title={title}
      source="serviço local"
      data={{ state: 'unbuilt', slice, label: 'Não feito' }}
    />
  );
}
export function SummaryValues({
  missingReason,
  title,
  source = 'SSH',
  age,
  rows,
  action,
  status,
}: {
  title: string;
  source?: string;
  age?: string;
  missingReason?: string;
  rows: [string, ReactNode, ReactNode?][];
  action?: ReactNode;
  status?: ReadingUpdateStatus;
}) {
  return (
    <DataBlock
      title={title}
      source={source}
      age={age}
      actions={action}
      data={readingUpdateState(
        missingReason ? (
          <>
            <p className="muted">— {missingReason}</p>
            <KeyValues
              rows={rows.map(([label, value, action]) => [
                label,
                value == null ||
                value === '' ||
                value === 'Não informado nesta leitura' ? (
                  <span title={missingReason}>—</span>
                ) : (
                  value
                ),
                action,
              ])}
            />
          </>
        ) : (
          <KeyValues rows={rows} />
        ),
        status,
      )}
    />
  );
}
