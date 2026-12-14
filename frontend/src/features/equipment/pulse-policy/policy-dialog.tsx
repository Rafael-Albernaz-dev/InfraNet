import { useState } from 'react';
import { Button } from '../../../shared/ui/Button';
import { Dialog } from '../../../shared/ui/Dialog';
import { Select } from '../../../shared/ui/Select';
import { equipmentType } from '../equipment-layout';
import type {
  Policy,
  PolicyCatalog,
  PolicyOption,
  PolicyRule,
  PolicyTarget,
} from '../../../platform/wails/pulse-policy';
import { PolicyFields } from './policy-fields';
import {
  emptyPolicy,
  numericPolicy,
  outageTime,
  policyDraft,
  policyValidation,
  targetId,
  targetType,
} from './policy-values';

export type PolicyCommand = {
  target: PolicyTarget;
  revision: number;
  policy: Policy;
  remove?: boolean;
};

function chooseOptions(
  catalog: PolicyCatalog,
  kind: string,
  editing?: PolicyRule,
) {
  const used = new Set(catalog.rules.map((rule) => targetId(rule.target)));
  return catalog.targets.filter(
    ({ target }) =>
      targetType(target) === kind &&
      (!used.has(targetId(target)) ||
        targetId(editing?.target || {}) === targetId(target)),
  );
}

function RuleTarget(p: {
  kind: string;
  selected: string;
  choices: PolicyOption[];
  locked: boolean;
  changeKind: (kind: string) => void;
  select: (id: string) => void;
}) {
  return (
    <>
      <fieldset>
        <legend>Aplicar em</legend>
        {['Grupo', 'Equipamento'].map((kind) => (
          <label className="campo pulse-policy-choice" key={kind}>
            <input
              name="pulse-policy-target"
              type="radio"
              checked={p.kind === kind}
              disabled={p.locked}
              onChange={() => p.changeKind(kind)}
            />{' '}
            {kind}
          </label>
        ))}
      </fieldset>
      <label className="pulse-policy-select">
        {p.kind}
        <Select
          aria-label={p.kind}
          value={p.selected}
          disabled={p.locked}
          onChange={(event) => p.select(event.target.value)}
        >
          <option value="">Escolha…</option>
          {p.choices.map((choice) => (
            <option
              value={targetId(choice.target)}
              key={targetId(choice.target)}
            >
              {choice.path || `${choice.name} · ${equipmentType(choice.role)}`}
            </option>
          ))}
        </Select>
      </label>
      {p.kind === 'Grupo' && (
        <p className="muted">
          Vale para o grupo e todos os grupos dentro dele, menos onde houver
          regra mais específica.
        </p>
      )}
    </>
  );
}

function RuleSummary(p: {
  error?: string;
  choice?: PolicyOption;
  policy: Policy;
}) {
  if (p.error)
    return (
      <p className="msg-erro" role="alert">
        {p.error}
      </p>
    );
  if (!p.choice)
    return <p className="muted">Deixe vazio o campo que deve herdar.</p>;
  const { inherited, devices } = p.choice;
  const time = outageTime(
    p.policy.ping_seconds || inherited.ping_seconds,
    p.policy.losses_to_offline || inherited.losses_to_offline,
  );
  return (
    <p className="muted" role="status">
      Vale para {devices} {devices === 1 ? 'equipamento' : 'equipamentos'}.
      Queda aparece em cerca de {time}.
    </p>
  );
}

function useRuleDraft(catalog: PolicyCatalog, editing?: PolicyRule) {
  const [kind, setKind] = useState(
    editing ? targetType(editing.target) : 'Grupo',
  );
  const [selected, select] = useState(editing ? targetId(editing.target) : '');
  const [draft, change] = useState(policyDraft(editing?.policy || emptyPolicy));
  const [revision, setRevision] = useState(editing?.revision || 0);
  const choices = chooseOptions(catalog, kind, editing);
  const choice =
    editing || choices.find(({ target }) => targetId(target) === selected);
  const choose = (id: string) => {
    select(id);
    setRevision(
      choices.find(({ target }) => targetId(target) === id)?.revision || 0,
    );
  };
  const changeKind = (next: string) => {
    setKind(next);
    choose('');
  };
  return {
    kind,
    selected,
    draft,
    change,
    revision,
    choices,
    choice,
    choose,
    changeKind,
  };
}

export function PolicyRuleDialog(p: {
  catalog: PolicyCatalog;
  editing?: PolicyRule;
  close: () => void;
  save: (command: PolicyCommand) => void;
  saving: boolean;
  writeError: string;
}) {
  const {
    kind,
    selected,
    draft,
    change,
    revision,
    choices,
    choice,
    choose,
    changeKind,
  } = useRuleDraft(p.catalog, p.editing);
  const policy = numericPolicy(draft);
  const error = policyValidation(draft);
  const dirty = Object.values(draft).some((value) => value !== '');
  const canSave = Boolean(choice && !error && dirty && !p.saving);
  const title = p.editing
    ? `Editar regra · ${p.editing.name}`
    : 'Nova regra de ping e leitura';
  return (
    <Dialog title={title} close={p.close} showClose={false}>
      <form
        className="pulse-policy-dialog"
        onSubmit={(event) => {
          event.preventDefault();
          if (choice && canSave)
            p.save({ target: choice.target, revision, policy });
        }}
        noValidate
      >
        <RuleTarget
          kind={kind}
          selected={selected}
          choices={choices}
          locked={!!p.editing}
          changeKind={changeKind}
          select={choose}
        />
        <PolicyFields
          values={draft}
          change={change}
          inherited={choice?.inherited || p.catalog.default.effective}
          disabled={p.saving}
        />
        <RuleSummary error={error} choice={choice} policy={policy} />
        {p.writeError && (
          <p className="inline-error" role="alert">
            {p.writeError}
          </p>
        )}
        <div className="foot">
          <Button onClick={p.close} disabled={p.saving}>
            Cancelar
          </Button>
          <Button
            type="submit"
            kind="primary"
            disabled={!canSave}
            title={choice && !dirty ? 'Preencha ao menos um campo' : undefined}
          >
            Salvar regra
          </Button>
        </div>
      </form>
    </Dialog>
  );
}

export function RemovePolicyDialog(p: {
  rule: PolicyRule;
  save: (command: PolicyCommand) => void;
  close: () => void;
  saving: boolean;
  writeError: string;
}) {
  const { rule } = p;
  const name = rule.target.group_id ? `grupo ${rule.name}` : rule.name;
  return (
    <Dialog
      title={`Remover a regra de ${name}?`}
      close={p.close}
      showClose={false}
    >
      <p>
        {rule.in_use}{' '}
        {rule.in_use === 1 ? 'equipamento volta' : 'equipamentos voltam'} a
        seguir o grupo de cima ou o padrão da empresa na próxima ronda.
      </p>
      <p className="muted">
        A regra pode ser criada de novo depois; o histórico de quedas não muda.
      </p>
      {p.writeError && (
        <p className="inline-error" role="alert">
          {p.writeError}
        </p>
      )}
      <div className="foot">
        <Button onClick={p.close} disabled={p.saving}>
          Cancelar
        </Button>
        <Button
          kind="primary"
          disabled={p.saving}
          onClick={() =>
            p.save({
              target: rule.target,
              revision: rule.revision,
              policy: emptyPolicy,
              remove: true,
            })
          }
        >
          Remover regra
        </Button>
      </div>
    </Dialog>
  );
}
