import { Fragment } from 'react';
import type { Credential, Device, Job } from './equipment-api';
import { equipmentAPI as api } from './equipment-api';
import { equipmentAccessFailure } from './equipment-access-state';
import { id } from './equipment-reading-format';
import { useDisplayNow } from './equipment-snapshot';
import type { EquipmentPerformFn } from './equipment-state';
import {
  formatDate,
  formatDuration,
  formatTrustOrigin,
} from './network-format';
import { Button } from '../../shared/ui/Button';
import { automaticMACTrust } from './radio-contract';
function SSHKeyDetails(p: {
  selected: Device;
  locked: boolean;
  job?: Job;
  resetOperationRef: React.MutableRefObject<string>;
  setResetTrust: (v: boolean) => void;
}) {
  const { selected, locked, job, resetOperationRef, setResetTrust } = p;
  if (!selected.fingerprint) return null;
  return (
    <details className="det">
      <summary>Detalhes da chave SSH</summary>
      <p className="mono">{selected.fingerprint}</p>
      <p>
        {formatTrustOrigin(
          selected.trust_acceptance?.mode || selected.trust_origin,
        )}{' '}
        ·{' '}
        {selected.trust_acceptance?.accepted_at
          ? formatDate(selected.trust_acceptance.accepted_at)
          : 'Data não registrada'}
      </p>
      <Button
        disabled={locked || job?.state === 'RUNNING'}
        onClick={() => {
          resetOperationRef.current = id();
          setResetTrust(true);
        }}
      >
        Redefinir confiança
      </Button>
    </details>
  );
}
export function EquipmentAccessDetails(p: {
  selected: Device;
  credentials: Credential[];
  locked: boolean;
  job?: Job;
  detailOpen: boolean;
  resetOperationRef: React.MutableRefObject<string>;
  setResetTrust: (v: boolean) => void;
}) {
  const { selected, credentials } = p;
  const now = useDisplayNow();
  const alias =
    credentials.find((c) => c.id === selected.credential_id)?.alias ||
    (selected.credential_id ? 'Acesso salvo' : 'Não vinculada');
  const at = selected.result?.observed_at;
  const failure = equipmentAccessFailure(selected);
  const rows: [string, React.ReactNode][] = [
    ['Endereço', `${selected.address}:${selected.port}`],
    ['Credencial', alias],
    [
      'Última leitura válida',
      at
        ? 'há ' + formatDuration((now - Date.parse(at)) / 1000)
        : 'Ainda sem leitura',
    ],
    ...(failure
      ? [
          [
            'Última tentativa',
            <AccessAttempt key="attempt" failure={failure} />,
          ] as [string, React.ReactNode],
        ]
      : []),
    ['Chave SSH', keyAcceptanceLabel(selected)],
  ];
  return (
    <>
      <dl className="kv">
        {rows.map(([key, value]) => (
          <Fragment key={key}>
            <dt>{key}</dt>
            <dd>{value}</dd>
          </Fragment>
        ))}
      </dl>
      <SSHKeyDetails {...p} />
    </>
  );
}
function AccessAttempt({
  failure,
}: {
  failure: NonNullable<ReturnType<typeof equipmentAccessFailure>>;
}) {
  return (
    <>
      <span className="st-aviso">{failure.cause}</span>
      {failure.at && <> · {formatDate(failure.at)}</>}
    </>
  );
}

export function EquipmentSecondaryActions(p: {
  selected: Device;
  connected: boolean;
  locked: boolean;
  job?: Job;
  profile: string;
  activation: string;
  startOperation: (kind: 'query' | 'inspect', d: Device) => Promise<void>;
  setError: (v: string) => void;
  setForm: (d: Device | undefined) => void;
  setSelected: (d: Device | undefined) => void;
  perform: EquipmentPerformFn;
}) {
  const { selected } = p;
  return (
    <>
      <Button
        label="Editar equipamento"
        disabled={!p.connected}
        onClick={() => {
          p.setError('');
          p.setForm(selected);
        }}
      >
        Editar
      </Button>
      <Button
        disabled={p.locked || !selected.active || p.job?.state === 'RUNNING'}
        onClick={() => void p.startOperation('inspect', selected)}
      >
        Verificar identidade
      </Button>
      <Button
        disabled={p.locked}
        onClick={() =>
          void p.perform(
            () =>
              api.active(
                p.profile,
                p.activation,
                selected.id,
                id(),
                selected.revision,
                !selected.active,
              ),
            (r) => {
              if (r.data?.device) p.setSelected(r.data.device);
            },
          )
        }
      >
        {selected.active ? 'Desativar' : 'Reativar'}
      </Button>
    </>
  );
}

function keyAcceptanceLabel(device: Device) {
  if (!device.fingerprint)
    return 'O app tenta sozinho quando o equipamento responder';
  const at = device.trust_acceptance?.accepted_at;
  if (device.trust_acceptance?.mode === automaticMACTrust) {
    const proof = device.trust_acceptance.proof;
    return `Nova, aceita sozinha${at ? ' em ' + formatDate(at) : ''}${proof ? ' · prova: ' + proof : ''}`;
  }
  return `Guardada sozinha no primeiro acesso · ${at ? formatDate(at) : 'Data não registrada'}`;
}
