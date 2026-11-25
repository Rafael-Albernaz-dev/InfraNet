import { useEffect, useState } from 'react';
import { equipmentAPI, type Credential } from '../equipment/equipment-api';
import type { CPEBindStage, RadioInput } from '../equipment/radio-api';
import { RadioModes } from '../equipment/radio-contract';
import { Button } from '../../shared/ui/Button';
import { Dialog } from '../../shared/ui/Dialog';
import { Field } from '../../shared/ui/Field';
import { KeyValues } from '../../shared/ui/KeyValues';
import { Select } from '../../shared/ui/Select';
import type { CPEBindTarget } from './cpe-bind-target';
import { useCPEBindJob } from './cpe-bind-job';

type BindProps = {
  profile: string;
  activation: string;
  target?: CPEBindTarget;
  openEquipment?: (id: string) => void;
  blocked?: boolean;
  label?: string;
  compact?: boolean;
};

type DialogProps = BindProps & { target: CPEBindTarget; close: () => void };

export function BindCPE(p: BindProps) {
  const [selection, select] = useState<CPEBindTarget>();
  return (
    <>
      {p.target && (
        <Button
          kind={p.compact ? undefined : 'primary'}
          className={p.compact ? 'lin-btn' : undefined}
          disabled={p.blocked || !p.openEquipment}
          onClick={(event) => {
            event.stopPropagation();
            select(p.target);
          }}
        >
          {p.label || 'Vincular'}
        </Button>
      )}
      {selection && (
        <div
          className="bind-dialog-scope"
          onClick={(event) => event.stopPropagation()}
        >
          <BindCPEDialog
            {...p}
            target={selection}
            close={() => select(undefined)}
          />
        </div>
      )}
    </>
  );
}

function useBindCredentials(profile: string, activation: string) {
  const [credentials, setCredentials] = useState<Credential[]>([]);
  const [selected, select] = useState('');
  const [error, setError] = useState('');
  useEffect(() => {
    let alive = true;
    void equipmentAPI
      .credentials(profile, activation, 0)
      .then((result) => {
        if (!alive) return;
        if (
          result.code !== 'OK' ||
          result.profile_id !== profile ||
          result.activation_id !== activation
        ) {
          setError('Credenciais indisponíveis.');
          return;
        }
        setCredentials(result.data?.credentials || []);
        select(result.data?.credential_defaults?.cpe || '');
      })
      .catch(() => {
        if (alive) setError('Credenciais indisponíveis.');
      });
    return () => {
      alive = false;
    };
  }, [profile, activation]);
  return { credentials, selected, select, error };
}

function useBindDialog(p: DialogProps) {
  const [input, setInput] = useState<RadioInput>();
  const [address, setAddress] = useState(p.target.address);
  const credentials = useBindCredentials(p.profile, p.activation);
  const job = useCPEBindJob(
    {
      profile: p.profile,
      activation: p.activation,
    },
    input,
  );
  const refusal = job.result?.refused;
  const sameCredential = input?.bind?.credential_id === credentials.selected;
  const sameForm = sameCredential && input?.bind?.address === address;
  function submit(withoutEntry: boolean) {
    const t = p.target;
    setInput({
      device_id: t.concentrator,
      operation_id: crypto.randomUUID(),
      revision: 0,
      mode: RadioModes.once,
      observation_id: t.observation,
      row_id: t.row,
      session_identity:
        t.row && t.mac && t.login
          ? { login: t.login, caller_id: t.mac, address: t.address }
          : undefined,
      bind: {
        ap_id: t.ap,
        mac: t.mac,
        interface: t.interface,
        address,
        credential_id: credentials.selected,
        refused_job_id: withoutEntry ? refusal : undefined,
      },
    });
  }
  return {
    input,
    address,
    setAddress,
    credentials,
    ...job,
    refusal,
    sameForm,
    sameCredential,
    submit,
  };
}

function BindCPEDialog(p: DialogProps) {
  const s = useBindDialog(p);
  const t = p.target;
  const linked = s.result?.linked;
  if (linked)
    return (
      <BindSuccess
        withoutEntry={Boolean(s.input?.bind?.refused_job_id)}
        close={() => {
          p.close();
          p.openEquipment?.(linked);
        }}
      />
    );
  const valid = !!s.address.trim() && !!s.credentials.selected && !s.busy;
  const canRead = valid && !(s.refusal && s.sameCredential);
  const canLinkWithoutAccess = Boolean(t.row && s.refusal && s.sameForm);
  return (
    <Dialog
      title={t.login ? `Vincular a CPE de ${t.login}` : 'Vincular a CPE'}
      close={p.close}
      portal
      dismissOnBackdrop={!s.busy}
      showClose={false}
    >
      <BindIdentity target={t} />
      <form
        onSubmit={(event) => {
          event.preventDefault();
          if (canRead) s.submit(false);
        }}
      >
        <BindFields target={t} state={s} />
        <BindActions
          close={p.close}
          submit={s.submit}
          canRead={canRead}
          canLinkWithoutAccess={canLinkWithoutAccess && valid}
          refused={Boolean(s.refusal)}
          busy={s.busy}
        />
      </form>
    </Dialog>
  );
}

function BindSuccess(p: { withoutEntry: boolean; close: () => void }) {
  return (
    <Dialog
      title="CPE vinculada com sucesso"
      close={p.close}
      portal
      dismissOnBackdrop={false}
      showClose={false}
    >
      <BindSteps withoutEntry={p.withoutEntry} busy={false} complete />
      <div className="actions bind-dialog-actions">
        <Button kind="primary" onClick={p.close}>
          Fechar
        </Button>
      </div>
    </Dialog>
  );
}

function BindFields({
  target: t,
  state: s,
}: {
  target: CPEBindTarget;
  state: ReturnType<typeof useBindDialog>;
}) {
  return (
    <>
      <Field
        label="IP da CPE"
        layout="form"
        placeholder="IP de gerência"
        value={s.address}
        onChange={(event) => s.setAddress(event.target.value)}
        required
        disabled={s.busy}
      />
      <p className="muted">
        {t.row
          ? 'É o IP da sessão PPPoE. A CPE segue o login quando ele reconectar.'
          : 'Em bridge, a CPE não disca: informe o IP de gerência dela.'}
      </p>
      <label className="form-field">
        <span>Credencial</span>
        <Select
          value={s.credentials.selected}
          onChange={(event) => s.credentials.select(event.target.value)}
          required
          disabled={s.busy}
        >
          <option value="">Selecione</option>
          {s.credentials.credentials.map((c) => (
            <option key={c.id} value={c.id}>
              {c.alias}
            </option>
          ))}
        </Select>
      </label>
      {(s.busy || s.result) && (
        <BindSteps
          stage={s.result?.stage}
          withoutEntry={Boolean(s.input?.bind?.refused_job_id)}
          busy={s.busy}
          firmwareError={s.result?.firmwareError}
        />
      )}
      <BindFailure result={s.result} credentialError={s.credentials.error} />
    </>
  );
}

function BindFailure({
  result,
  credentialError,
}: {
  result: ReturnType<typeof useCPEBindJob>['result'];
  credentialError: string;
}) {
  const error = (result?.firmwareError ? '' : result?.error) || credentialError;
  if (!error) return null;
  return (
    <div role="alert">
      <p>{error}</p>
      {result?.sshHelp && (
        <ul>
          <li>
            Confira o endereço de gerência e se a rede ou VPN alcança a porta
            SSH.
          </li>
          <li>
            O acesso web pode funcionar com SSH desligado. Na Intelbras WOM,
            confira Sistema › Gerenciamento de Acesso › Gerenciamento via
            Terminal (SSH2).
          </li>
          <li>
            Reabra a tentativa após confirmar o acesso de gerenciamento. O
            vínculo depende da leitura do MAC da WLAN.
          </li>
        </ul>
      )}
    </div>
  );
}

const bindStepLabels: Record<CPEBindStage, string> = {
  ap_registration: 'Confirmar a estação na Registration do AP',
  cpe_read: 'Conectar por SSH e ler modelo, firmware e sinal',
  wlan_check: 'Conferir o MAC da WLAN com o MAC visto no AP',
  save_link: 'Salvar o vínculo no InfraNet',
};

function BindSteps(p: {
  stage?: CPEBindStage;
  withoutEntry: boolean;
  busy: boolean;
  complete?: boolean;
  firmwareError?: string;
}) {
  const steps: CPEBindStage[] = p.withoutEntry
    ? ['ap_registration', 'save_link']
    : ['ap_registration', 'cpe_read', 'wlan_check', 'save_link'];
  const current = p.complete
    ? steps.length
    : steps.indexOf(p.stage || 'ap_registration');
  return (
    <ol className="fases" aria-label="Etapas do vínculo" aria-live="polite">
      {steps.map((step, index) => (
        <li
          key={step}
          className={index < current ? 'feito' : undefined}
          aria-current={index === current ? 'step' : undefined}
        >
          {index < current && <span aria-hidden="true">✓ </span>}
          <span className={index === current && p.busy ? 'spin' : undefined}>
            {bindStepLabels[step]}
          </span>
          {index === current && p.firmwareError && (
            <p role="alert">{p.firmwareError}</p>
          )}
          {index > current && p.firmwareError && <span> · Não executada</span>}
        </li>
      ))}
    </ol>
  );
}

function BindActions(p: {
  close: () => void;
  submit: (withoutEntry: boolean) => void;
  canRead: boolean;
  canLinkWithoutAccess: boolean;
  refused: boolean;
  busy: boolean;
}) {
  const readyLabel = p.refused ? 'Tentar de novo' : 'Vincular e abrir a CPE';
  return (
    <div className="actions bind-dialog-actions">
      <Button onClick={p.close}>Cancelar</Button>
      <Button kind="primary" type="submit" disabled={!p.canRead}>
        {p.busy ? 'Vinculando…' : readyLabel}
      </Button>
      {p.canLinkWithoutAccess && (
        <Button onClick={() => p.submit(true)}>Vincular sem entrar</Button>
      )}
    </div>
  );
}

function BindIdentity({ target: t }: { target: CPEBindTarget }) {
  const rows: [string, React.ReactNode][] = [
    ['AP', [t.apName, t.interface].filter(Boolean).join(' · ')],
    ['MAC no AP', t.mac || 'Confirmado na sessão'],
    [
      'Login',
      t.login ? (
        <>
          {t.login} · <strong className="st-on">caller-id confere</strong>
        </>
      ) : (
        'Login não achado'
      ),
    ],
  ];
  return (
    <>
      <p>O app já sabe o AP e o MAC. Falta entrar na antena.</p>
      <KeyValues rows={rows} />
    </>
  );
}
