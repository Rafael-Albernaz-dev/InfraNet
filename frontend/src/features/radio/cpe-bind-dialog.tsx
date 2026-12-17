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
import {
  BIND_STEP_LABELS,
  BIND_STEP_ORDER,
  useCPEBindJob,
} from './cpe-bind-job';
import { BindWhyFailedDialog, InlineNewCredential } from './cpe-bind-extras';

import { useBindOccupants } from './cpe-bind-occupants';
const NEW_CREDENTIAL_VALUE = '__nova';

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
  const [creating, setCreating] = useState(false);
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
  const addAndSelect = (created: Credential) => {
    setCredentials((prev) =>
      prev.some((c) => c.id === created.id) ? prev : [...prev, created],
    );
    select(created.id);
    setCreating(false);
  };
  return {
    credentials,
    selected,
    select,
    error,
    creating,
    setCreating,
    addAndSelect,
  };
}

function useBindDialog(p: DialogProps) {
  const [input, setInput] = useState<RadioInput>();
  const [address, setAddress] = useState(p.target.address);
  const [showWhy, setShowWhy] = useState(false);
  const credentials = useBindCredentials(p.profile, p.activation);
  const occupants = useBindOccupants(
    p.profile,
    p.activation,
    address,
    p.target.login,
  );
  const job = useCPEBindJob(
    { profile: p.profile, activation: p.activation },
    input,
  );
  const refusal = job.result?.refused;
  const sameCredential = input?.bind?.credential_id === credentials.selected;
  const sameForm = sameCredential && input?.bind?.address === address;
  function submit(withoutEntry: boolean) {
    const t = p.target;
    setShowWhy(false);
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
    mount: occupants.mount,
    notice: job.result?.error ? undefined : occupants.notice,
    ...job,
    result:
      job.result?.unconfirmed &&
      input?.bind?.address === address &&
      occupants.conflict
        ? { ...job.result, error: occupants.conflict }
        : job.result,
    refusal,
    sameForm,
    sameCredential,
    showWhy,
    setShowWhy,
    submit,
  };
}

function bindPermissions(
  s: Omit<ReturnType<typeof useBindDialog>, 'mount'>,
  t: CPEBindTarget,
) {
  const valid =
    !!s.address.trim() &&
    !!s.credentials.selected &&
    !s.busy &&
    !s.credentials.creating;
  const canRead = valid && !(s.refusal && s.sameCredential);
  const canLinkWithoutAccess = Boolean(
    t.row && s.refusal && s.sameForm && valid,
  );
  return { canRead, canLinkWithoutAccess };
}

function BindCPEDialog(p: DialogProps) {
  const { mount, ...s } = useBindDialog(p);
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
  if (s.showWhy && s.result?.error)
    return (
      <BindWhyFailedDialog
        target={t}
        stage={s.result.stage}
        error={s.result.error}
        kind={s.result.failureKind || 'other'}
        back={() => s.setShowWhy(false)}
      />
    );
  const { canRead, canLinkWithoutAccess } = bindPermissions(s, t);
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
        ref={mount}
        onSubmit={(event) => {
          event.preventDefault();
          if (canRead) s.submit(false);
        }}
      >
        <BindFields
          target={t}
          state={s}
          profile={p.profile}
          activation={p.activation}
        />
        <BindActions
          close={p.close}
          submit={s.submit}
          canRead={canRead}
          showWithoutAccess={Boolean(t.row && s.refusal)}
          canLinkWithoutAccess={canLinkWithoutAccess}
          refused={Boolean(s.refusal)}
          sameCredential={s.sameCredential}
          hasError={Boolean(s.result?.error)}
          onWhy={() => s.setShowWhy(true)}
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
  profile,
  activation,
}: {
  target: CPEBindTarget;
  state: Omit<ReturnType<typeof useBindDialog>, 'mount'>;
  profile: string;
  activation: string;
}) {
  return (
    <>
      {s.notice && <p role="status">{s.notice}</p>}
      <Field
        label="IP da CPE"
        layout="form"
        title={
          t.row
            ? 'A CPE acompanha o login nas reconexões.'
            : 'Em bridge, use o IP de gerência da CPE.'
        }
        placeholder="IP de gerência"
        value={s.address}
        onChange={(event) => s.setAddress(event.target.value)}
        required
        disabled={s.busy}
      />
      <label className="form-field">
        <span>Credencial</span>
        <Select
          value={s.credentials.selected}
          onChange={(event) => {
            if (event.target.value === NEW_CREDENTIAL_VALUE) {
              s.credentials.setCreating(true);
            } else {
              s.credentials.select(event.target.value);
            }
          }}
          required
          disabled={s.busy || s.credentials.creating}
        >
          <option value="">Selecione</option>
          {s.credentials.credentials.map((c) => (
            <option key={c.id} value={c.id}>
              {c.alias}
            </option>
          ))}
          <option value={NEW_CREDENTIAL_VALUE}>+ Nova credencial…</option>
        </Select>
      </label>
      {s.credentials.creating && (
        <InlineNewCredential
          profile={profile}
          activation={activation}
          disabled={s.busy}
          onCancel={() => s.credentials.setCreating(false)}
          onCreated={s.credentials.addAndSelect}
        />
      )}
      {s.result?.error && !s.result.stage && (
        <p role="alert">{s.result.error}</p>
      )}
      <BindSteps
        stage={s.result?.stage}
        withoutEntry={Boolean(s.input?.bind?.refused_job_id)}
        busy={s.busy}
        started={Boolean(s.busy || s.result)}
        error={s.result?.error}
      />
      {s.credentials.error && <p role="alert">{s.credentials.error}</p>}
    </>
  );
}

function BindSteps(p: {
  stage?: CPEBindStage;
  withoutEntry: boolean;
  busy: boolean;
  started?: boolean;
  complete?: boolean;
  error?: string;
}) {
  const steps: readonly CPEBindStage[] = p.withoutEntry
    ? ['ap_registration', 'save_link']
    : BIND_STEP_ORDER;
  const active = Boolean(p.started || p.complete);
  const stageIndex = p.stage ? steps.indexOf(p.stage) : -1;
  const current = p.complete ? steps.length : stageIndex;
  return (
    <ol className="fases" aria-label="Etapas do vínculo" aria-live="polite">
      {steps.map((step, index) => {
        if (!active) return <li key={step}>{BIND_STEP_LABELS[step]}</li>;
        if (p.error && index === current) {
          return (
            <li key={step} className="erro111" aria-current="step">
              <span aria-hidden="true">✗ </span>
              <span>{BIND_STEP_LABELS[step]}</span>
              <div className="passo12" role="alert">
                {p.error}
              </div>
            </li>
          );
        }
        if (p.error && index > current) {
          return (
            <li key={step} className="muted">
              {BIND_STEP_LABELS[step]} · não executada
            </li>
          );
        }
        return (
          <li
            key={step}
            className={index < current ? 'feito' : undefined}
            aria-current={index === current ? 'step' : undefined}
          >
            {index < current && <span aria-hidden="true">✓ </span>}
            <span className={index === current && p.busy ? 'spin' : undefined}>
              {BIND_STEP_LABELS[step]}
            </span>
          </li>
        );
      })}
    </ol>
  );
}

function BindActions(p: {
  close: () => void;
  submit: (withoutEntry: boolean) => void;
  canRead: boolean;
  showWithoutAccess: boolean;
  canLinkWithoutAccess: boolean;
  refused: boolean;
  sameCredential: boolean;
  hasError: boolean;
  onWhy: () => void;
  busy: boolean;
}) {
  let readyLabel = p.hasError ? 'Tentar de novo' : 'Vincular e abrir a CPE';
  if (p.refused && !p.sameCredential) readyLabel = 'Testar outra credencial';
  const refusedTitle =
    p.refused && p.sameCredential
      ? 'Escolha ou crie outra credencial: esta foi recusada'
      : undefined;
  return (
    <div className="actions bind-dialog-actions">
      <Button onClick={p.close}>Cancelar</Button>
      {p.hasError && <Button onClick={p.onWhy}>Por que falhou?</Button>}
      {p.showWithoutAccess && (
        <Button
          disabled={!p.canLinkWithoutAccess}
          title="Salva pelo MAC do AP. A CPE fica sem acesso até trocar a credencial."
          onClick={() => p.submit(true)}
        >
          Vincular sem entrar
        </Button>
      )}
      <Button
        kind="primary"
        type="submit"
        disabled={!p.canRead}
        title={refusedTitle}
      >
        {p.busy ? 'Vinculando…' : readyLabel}
      </Button>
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
      <KeyValues rows={rows} />
    </>
  );
}
