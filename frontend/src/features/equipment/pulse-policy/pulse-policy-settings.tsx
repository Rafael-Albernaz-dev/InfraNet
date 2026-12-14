import { useState, type ReactNode } from 'react';
import { DataBlock, type DataState } from '../../../shared/ui/DataBlock';
import { useCollector } from '../../access/collector/collector-context';
import type {
  PolicyCatalog,
  PolicyRule,
} from '../../../platform/wails/pulse-policy';
import { CompanyPolicy } from './company-policy';
import { PolicyInUse, PolicyRules } from './policy-tables';
import {
  PolicyRuleDialog,
  RemovePolicyDialog,
  type PolicyCommand,
} from './policy-dialog';
import {
  usePolicyAge,
  usePolicyWrite,
  usePulsePolicies,
} from './use-pulse-policy';
import './pulse-policy.css';

type Props = {
  profile: string;
  activation: string;
  openEquipment?: (id: string) => void;
};
type Editing = { kind: 'add' } | { kind: 'edit' | 'remove'; rule: PolicyRule };
const source = 'coletor';

function savedMessage(command: PolicyCommand) {
  if (command.remove) return 'Regra removida. Vale na próxima ronda.';
  const label =
    command.target.group_id || command.target.device_id
      ? 'Regra salva'
      : 'Padrão salvo';
  return label + '. Vale na próxima ronda; as perdas contam a partir de agora.';
}

function blockData(
  content: ReactNode,
  error: string,
  retry: () => void,
): DataState {
  if (error)
    return {
      state: 'failed',
      previous: content,
      reason: 'Falhou ao consultar os valores.',
      technical: error,
      retry,
    };
  return content ? { state: 'ready', content } : { state: 'loading' };
}

export function PulsePolicySettings({
  profile,
  activation,
  openEquipment,
}: Props) {
  const { technician } = useCollector();
  const { attach, doc, catalog, readError, status, received } =
    usePulsePolicies(profile, activation);
  const age = usePolicyAge(doc, received);
  const write = usePolicyWrite(profile, activation, status.retry);
  const [editing, setEditing] = useState<Editing>();
  const [onlyOverrides, setOnlyOverrides] = useState(false);
  const [message, setMessage] = useState('');
  const update = async (command: PolicyCommand) => {
    const ok = await write.submit(command);
    if (ok) {
      setMessage(savedMessage(command));
      setEditing(undefined);
    }
    return ok;
  };
  const show = (next?: Editing) => {
    write.clearError();
    setEditing(next);
  };
  const actions = technician
    ? undefined
    : {
        add: () => show({ kind: 'add' }),
        edit: (rule: PolicyRule) => show({ kind: 'edit', rule }),
        remove: (rule: PolicyRule) => show({ kind: 'remove', rule }),
      };
  return (
    <div ref={attach} className="pulse-policy-settings">
      <DataBlock
        title="Padrão da empresa"
        source={source}
        age={age}
        data={blockData(
          catalog && (
            <CompanyPolicy
              policy={catalog.default}
              technician={technician}
              saving={write.saving}
              message={message}
              writeError={editing ? '' : write.error}
              save={update}
            />
          ),
          readError,
          status.retry,
        )}
      />
      <DataBlock
        title="Regras por grupo e equipamento"
        source={source}
        age={age}
        data={blockData(
          catalog && (
            <PolicyRules
              rules={catalog.rules}
              actions={actions}
              open={openEquipment}
            />
          ),
          readError,
          status.retry,
        )}
      />
      <DataBlock
        title="Valor em uso por equipamento"
        source={source}
        age={age}
        data={blockData(
          catalog && (
            <PolicyInUse
              catalog={catalog}
              onlyOverrides={onlyOverrides}
              setOnlyOverrides={setOnlyOverrides}
              open={openEquipment}
            />
          ),
          readError,
          status.retry,
        )}
      />
      {!technician && (
        <PolicyEditor
          catalog={catalog}
          editing={editing}
          close={() => show()}
          save={update}
          saving={write.saving}
          writeError={write.error}
        />
      )}
    </div>
  );
}

function PolicyEditor({
  catalog,
  editing,
  ...actions
}: {
  catalog?: PolicyCatalog;
  editing?: Editing;
  close: () => void;
  save: (command: PolicyCommand) => void;
  saving: boolean;
  writeError: string;
}) {
  if (!catalog || !editing) return null;
  if (editing.kind === 'remove')
    return <RemovePolicyDialog rule={editing.rule} {...actions} />;
  return (
    <PolicyRuleDialog
      catalog={catalog}
      editing={editing.kind === 'edit' ? editing.rule : undefined}
      {...actions}
    />
  );
}
