import { Button } from '../../../shared/ui/Button';
import { Checkbox } from '../../../shared/ui/Checkbox';
import { DataTable } from '../../../shared/ui/DataTable';
import { RadioRoles } from '../radio-contract';
import { equipmentType } from '../equipment-layout';
import type {
  Policy,
  PolicyCatalog,
  PolicyDevice,
  PolicyOption,
  PolicyRule,
  PolicySource,
} from '../../../platform/wails/pulse-policy';
import {
  outageTime,
  policyFields,
  targetId,
  targetType,
} from './policy-values';

const headers = [
  ['ping_seconds', 'Ping'],
  ['losses_to_offline', 'OFFLINE após'],
  ['read_seconds', 'Leitura'],
] as const;

function fieldValue(key: keyof Policy, value: number, inUse = false) {
  if (key === 'losses_to_offline')
    return `${value} pings${inUse ? ' perdidos' : ''}`;
  if (inUse && key === 'read_seconds' && value % 60 === 0)
    return `${value / 60} min`;
  return `${value} s`;
}

function deviceLink(p: {
  id: string;
  name: string;
  open?: (id: string) => void;
}) {
  return (
    <a
      href={`#ficha/${p.id}`}
      onClick={(event) => {
        if (
          !p.open ||
          event.ctrlKey ||
          event.metaKey ||
          event.shiftKey ||
          event.altKey
        )
          return;
        event.preventDefault();
        p.open(p.id);
      }}
    >
      {p.name}
    </a>
  );
}

function altered(rule: PolicyRule) {
  const at = rule.policy.altered_at;
  if (!at) return '—';
  const date = new Date(at);
  const day = date.toLocaleDateString('pt-BR', {
    day: '2-digit',
    month: '2-digit',
  });
  const time = date.toLocaleTimeString('pt-BR', {
    hour: '2-digit',
    minute: '2-digit',
  });
  return [`${day} ${time}`, rule.policy.altered_by].filter(Boolean).join(' · ');
}

type RuleActions = {
  add: () => void;
  edit: (rule: PolicyRule) => void;
  remove: (rule: PolicyRule) => void;
};

function RuleCells(p: {
  rule: PolicyRule;
  actions?: RuleActions;
  open?: (id: string) => void;
}) {
  const { rule, actions, open } = p;
  return (
    <>
      <td>
        {rule.target.device_id ? (
          deviceLink({ id: rule.target.device_id, name: rule.name, open })
        ) : (
          <span title={rule.path}>{rule.name}</span>
        )}
      </td>
      <td>{targetType(rule.target)}</td>
      {policyFields.map((key) => (
        <td key={key}>
          {rule.policy[key] ? (
            fieldValue(key, rule.policy[key])
          ) : (
            <span className="muted">herda</span>
          )}
        </td>
      ))}
      <td>
        ~
        {outageTime(
          rule.effective.ping_seconds,
          rule.effective.losses_to_offline,
        )}
      </td>
      <td>{rule.in_use}</td>
      <td>{altered(rule)}</td>
      {actions && (
        <td>
          <span className="pulse-policy-actions">
            <Button onClick={() => actions.edit(rule)}>Editar</Button>{' '}
            <Button onClick={() => actions.remove(rule)}>Remover</Button>
          </span>
        </td>
      )}
    </>
  );
}

export function PolicyRules(p: {
  rules: PolicyRule[];
  actions?: RuleActions;
  open?: (id: string) => void;
}) {
  return (
    <>
      <p className="muted">
        Campo vazio herda do grupo de cima ou do padrão. Um equipamento que muda
        de grupo passa a seguir a regra do grupo novo na próxima ronda.
      </p>
      <DataTable
        aria-label="Regras de ping e leitura"
        tableId={p.actions ? 'pulse-policy-rules' : 'pulse-policy-readonly'}
        filters={[
          {
            id: 'kind',
            label: 'Tipo',
            options: [
              { value: 'Grupo', label: 'Grupo' },
              { value: 'Equipamento', label: 'Equipamento' },
            ],
          },
        ]}
        emptyMessage={(_, hasRows) =>
          hasRows
            ? 'Nenhum resultado para estes filtros'
            : 'Nenhuma regra: todos seguem o padrão da empresa'
        }
        toolbarEnd={
          p.actions && (
            <Button kind="primary" onClick={p.actions.add}>
              Nova regra
            </Button>
          )
        }
      >
        <thead>
          <tr>
            <th data-column="target" data-fixed>
              Aplicada em
            </th>
            <th data-column="kind">Tipo</th>
            {headers.map(([key, label]) => (
              <th key={key} data-column={key}>
                {label}
              </th>
            ))}
            <th data-column="down">Queda em</th>
            <th data-column="used">Equip.</th>
            <th data-column="altered">Alterada</th>
            {p.actions && <th data-column="actions">Ações</th>}
          </tr>
        </thead>
        <tbody>
          {p.rules.map((rule) => (
            <tr
              key={targetId(rule.target)}
              data-id={targetId(rule.target)}
              data-kind={targetType(rule.target)}
            >
              {RuleCells({ rule, actions: p.actions, open: p.open })}
            </tr>
          ))}
        </tbody>
      </DataTable>
    </>
  );
}

function originLabel(source: PolicySource, options: Map<string, PolicyOption>) {
  if (source.kind === 'device') return 'este equipamento';
  if (source.kind !== 'group' || !source.id) return '';
  const group = options.get(source.id);
  return group ? `grupo ${group.name}` : '';
}

function DeviceValue(p: {
  device: PolicyDevice;
  field: keyof Policy;
  standard: Policy;
  options: Map<string, PolicyOption>;
}) {
  if (p.field === 'read_seconds' && !p.device.read_ssh) {
    return (
      <abbr
        title={
          p.device.role === RadioRoles.cpe
            ? 'CPE: ronda leve a cada 15–30 min e completa ao abrir o cliente; fica fora desta regra'
            : 'Este papel não tem leitura contínua por SSH'
        }
      >
        —
      </abbr>
    );
  }
  const value = p.device.effective[p.field];
  const origin =
    value !== p.standard[p.field] &&
    originLabel(p.device.sources[p.field], p.options);
  return (
    <>
      {fieldValue(p.field, value, true)}
      {origin && <span className="muted"> · {origin}</span>}
    </>
  );
}

export function PolicyInUse(p: {
  catalog: PolicyCatalog;
  onlyOverrides: boolean;
  setOnlyOverrides: (value: boolean) => void;
  open?: (id: string) => void;
}) {
  const standard = p.catalog.default.effective;
  const devices = p.catalog.devices.filter(
    (device) =>
      !p.onlyOverrides ||
      policyFields.some(
        (key) =>
          (key !== 'read_seconds' || device.read_ssh) &&
          device.effective[key] !== standard[key],
      ),
  );
  const options = new Map(
    p.catalog.targets.map((option) => [targetId(option.target), option]),
  );
  const roles = [...new Set(p.catalog.devices.map(({ role }) => role))].map(
    (role) => ({ value: role, label: equipmentType(role) }),
  );
  return (
    <>
      <label className="pulse-policy-only">
        <Checkbox
          checked={p.onlyOverrides}
          onChange={(event) => p.setOnlyOverrides(event.target.checked)}
        />{' '}
        Só os que fogem do padrão
      </label>
      <DataTable
        aria-label="Valor em uso por equipamento"
        tableId="pulse-policy-devices"
        filters={[
          {
            id: 'role',
            label: 'Papel',
            options: roles,
            matches: (row, value) => row.props['data-role'] === value,
          },
        ]}
        emptyMessage={(_, hasRows) =>
          hasRows
            ? 'Nenhum resultado para estes filtros'
            : 'Todos seguem o padrão da empresa'
        }
      >
        <thead>
          <tr>
            <th data-column="device" data-fixed>
              Equipamento
            </th>
            <th data-column="role">Papel</th>
            <th data-column="group">Grupo</th>
            {headers.map(([key, label]) => (
              <th key={key} data-column={key}>
                {label}
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {devices.map((device) => (
            <tr key={device.id} data-id={device.id} data-role={device.role}>
              <td>
                {deviceLink({ id: device.id, name: device.name, open: p.open })}
              </td>
              <td>{equipmentType(device.role)}</td>
              <td>{device.group || '—'}</td>
              {policyFields.map((field) => (
                <td key={field}>
                  <DeviceValue
                    device={device}
                    field={field}
                    standard={standard}
                    options={options}
                  />
                </td>
              ))}
            </tr>
          ))}
        </tbody>
      </DataTable>
    </>
  );
}
