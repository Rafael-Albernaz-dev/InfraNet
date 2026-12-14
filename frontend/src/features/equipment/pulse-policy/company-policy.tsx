import { useState } from 'react';
import { Button } from '../../../shared/ui/Button';
import type { PolicyDefault } from '../../../platform/wails/pulse-policy';
import type { PolicyCommand } from './policy-dialog';
import {
  numericPolicy,
  outageTime,
  policyDraft,
  policyFields,
  policyValidation,
  type PolicyDraft,
} from './policy-values';
import { PolicyFields } from './policy-fields';

export function CompanyPolicy(p: {
  policy: PolicyDefault;
  technician: boolean;
  saving: boolean;
  writeError: string;
  message: string;
  save: (command: PolicyCommand) => Promise<boolean>;
}) {
  const [edit, setEdit] = useState<{ values: PolicyDraft; revision: number }>();
  const committed = policyDraft(p.policy.effective);
  const draft = edit?.values || committed;
  const values = numericPolicy(draft);
  const dirty = policyFields.some((key) => draft[key] !== committed[key]);
  const error = policyValidation(draft, true);
  const change = (values: PolicyDraft) =>
    setEdit({ values, revision: edit?.revision ?? p.policy.own.revision });
  const submit = async () => {
    if (!dirty || error || p.saving || p.technician) return;
    const ok = await p.save({
      target: {},
      revision: edit?.revision ?? p.policy.own.revision,
      policy: values,
    });
    if (ok) setEdit(undefined);
  };
  return (
    <form
      className="company-pulse-policy"
      noValidate
      onSubmit={(event) => {
        event.preventDefault();
        void submit();
      }}
    >
      <p className="muted">
        O InfraNet pinga cada equipamento e lê concentradores e APs por SSH.
        Espaçar diminui a carga nos rádios, mas a queda demora mais para
        aparecer. Vale o mais específico: regra do equipamento, depois a do
        grupo mais próximo, depois este padrão.
      </p>
      {p.technician && (
        <p className="st-aviso" role="status">
          Você vê os valores; só o Administrador altera.
        </p>
      )}
      <PolicyFields
        company
        values={draft}
        change={change}
        disabled={p.saving || p.technician}
      />
      {error ? (
        <p className="msg-erro" role="alert">
          {error}
        </p>
      ) : (
        <p className="muted">
          Queda aparece em cerca de{' '}
          {outageTime(values.ping_seconds, values.losses_to_offline)}. Mínimos:
          10 s, 3 pings e 60 s, que é o que o app faz hoje; valores menores
          esperam a medição de capacidade do coletor. Máximos: 300 s, 10 pings e
          900 s.
        </p>
      )}
      {!p.technician && (
        <div className="actions">
          <Button
            type="submit"
            kind="primary"
            disabled={!dirty || !!error || p.saving}
          >
            Salvar padrão
          </Button>
          {dirty && (
            <Button onClick={() => setEdit(undefined)} disabled={p.saving}>
              Desfazer
            </Button>
          )}
        </div>
      )}
      {p.writeError && (
        <p className="inline-error" role="alert">
          {p.writeError}
        </p>
      )}
      {p.message && (
        <p className="muted" role="status">
          {p.message}
        </p>
      )}
    </form>
  );
}
