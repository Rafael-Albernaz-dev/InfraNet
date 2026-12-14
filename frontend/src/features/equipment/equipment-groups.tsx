import { groupOptions, groupPath } from './groups';
import { GroupSelect } from './group-select';
import {
  useEquipmentGroups,
  type GroupsProps,
  type GroupsModel,
} from './equipment-groups-state';
import { Button } from '../../shared/ui/Button';
import { Dialog } from '../../shared/ui/Dialog';
import { Field } from '../../shared/ui/Field';
import { DataBlock } from '../../shared/ui/DataBlock';
import { DataTable } from '../../shared/ui/DataTable';
import { Checkbox } from '../../shared/ui/Checkbox';
import { equipmentType } from './equipment-layout';
import {
  equipmentDisplayState,
  noAccessLabel,
  noAccessState,
} from './equipment-access-state';
import { EquipmentStateLabel } from './equipment-state-label';
import type { TableFilter } from '../../shared/ui/table-model';
import { roleGroups } from './equipment-role-options';
import {
  deviceRoute,
  useWorkspace,
  type WorkspaceActions,
} from '../../shared/workspace-context';
import './equipment-groups.css';

export function EquipmentGroups(p: GroupsProps) {
  const m = useEquipmentGroups(p);
  const title =
    m.selected === '*'
      ? 'Todos os equipamentos'
      : groupPath(m.s.groups, m.selected) || 'Sem grupo';
  return (
    <>
      <h1>Grupos</h1>
      <div className="equipment-groups-grid">
        <GroupTree m={m} />
        <DataBlock
          title={title}
          source="cadastro local"
          age="agora"
          data={{ state: 'ready', content: <GroupDevices m={m} /> }}
        />
      </div>
      {m.error && <p role="alert">{m.error}</p>}
      {m.edit && <GroupEditor m={m} />}
    </>
  );
}
function GroupTree({ m }: { m: GroupsModel }) {
  const groups = [
    { value: '*', label: 'Todos os equipamentos' },
    ...groupOptions(m.s.groups),
    { value: '', label: 'Sem grupo' },
  ];
  return (
    <DataBlock
      title="Grupos"
      source=""
      note="Cada equipamento fica em um grupo. Escolher um grupo mostra também os subgrupos."
      data={{
        state: 'ready',
        content: <GroupTreeContent m={m} groups={groups} />,
      }}
    />
  );
}
function GroupTreeContent({
  m,
  groups,
}: {
  m: GroupsModel;
  groups: { value: string; label: string }[];
}) {
  return (
    <>
      <ul className="equipment-group-tree" aria-label="Grupos">
        {groups.map((g) => {
          const group = m.s.groups.find((item) => item.id === g.value);
          const depth = group
            ? groupPath(m.s.groups, g.value).split(' › ').length - 1
            : 0;
          return (
            <li key={g.value} className={`group-depth-${depth}`}>
              <Button
                className={m.selected === g.value ? 'on' : ''}
                onClick={() => m.select(g.value)}
                aria-current={m.selected === g.value}
              >
                <span>{group?.name || g.label}</span>
                <span className="muted">
                  {m.count(g.value)}
                  <GroupAccessCount count={m.countNoAccess(g.value)} />
                </span>
              </Button>
            </li>
          );
        })}
      </ul>
      <GroupActions m={m} />
    </>
  );
}
function GroupAccessCount({ count }: { count: number }) {
  return count > 0 ? (
    <small className="st-aviso"> · {count} sem acesso</small>
  ) : null;
}

function GroupActions({ m }: { m: GroupsModel }) {
  return (
    <div className="actions actions-two-columns">
      <Button disabled={m.blocked} onClick={() => m.create('')}>
        Novo grupo
      </Button>
      <Button
        disabled={m.blocked || !m.real}
        onClick={() => m.create(m.selected)}
      >
        Novo subgrupo
      </Button>
      <Button
        disabled={m.blocked || !m.real}
        onClick={() =>
          m.real &&
          m.setEdit({
            mode: 'rename',
            id: m.real.id,
            parent: m.real.parent_id,
            name: m.real.name,
          })
        }
      >
        Renomear
      </Button>
      <Button
        disabled={m.blocked || !m.real || m.occupied}
        title="Só grupo vazio, sem equipamentos nem subgrupos, pode ser excluído"
        onClick={m.remove}
      >
        Excluir
      </Button>
    </div>
  );
}
function groupsFilters(): TableFilter[] {
  return [
    {
      id: 'role',
      label: 'Papel',
      options: roleGroups.flatMap(([, roles]) =>
        roles.map(([value, label]) => ({ value, label })),
      ),
      matches: (r, v) => r.props['data-role'] === v,
    },
    {
      id: 'state',
      label: 'Estado',
      options: [
        { value: 'ONLINE', label: 'ONLINE' },
        { value: 'OFFLINE', label: 'OFFLINE' },
        { value: noAccessState, label: noAccessLabel },
      ],
      matches: (r, v) => r.props['data-state'] === v,
    },
  ];
}
function GroupDevices({ m }: { m: GroupsModel }) {
  const ws = useWorkspace();
  return (
    <>
      {m.checked.length > 0 && (
        <div className="actions">
          <span>Mover para</span>
          <GroupSelect
            groups={m.s.groups}
            value={m.destination}
            change={m.setDestination}
          />
          <Button kind="primary" disabled={m.blocked} onClick={m.move}>
            Mover
          </Button>
        </div>
      )}
      <DataTable
        tableId="groups-equipment"
        className="groups-equipment-table"
        defaultColumns={['column-1', 'column-2', 'column-3', 'column-5']}
        filters={groupsFilters()}
        selection={{ ids: m.checked, change: m.setChecked }}
        emptyMessage={() => 'Nenhum equipamento neste grupo'}
        aria-label="Equipamentos do grupo"
      >
        <thead>
          <tr>
            <th></th>
            <th>Equipamento</th>
            <th>Estado</th>
            <th>Papel</th>
            <th>Grupo</th>
            <th>Endereço</th>
            <th>Modelo</th>
          </tr>
        </thead>
        <tbody>{m.devices.map((d) => renderGroupDeviceRow(d, m, ws))}</tbody>
      </DataTable>
    </>
  );
}

function renderGroupDeviceRow(
  d: GroupsModel['devices'][number],
  m: GroupsModel,
  ws?: WorkspaceActions,
) {
  const state = equipmentDisplayState(d, m.s.displayNow);
  const maintUntil = d.maintenance?.until
    ? Date.parse(d.maintenance.until)
    : NaN;
  return (
    <tr
      key={d.id}
      data-row-id={d.id}
      data-role={d.role}
      data-state={state}
      data-inativa={!d.active ? '' : undefined}
      className="click"
      tabIndex={0}
      onClick={(e) => {
        if ((e.ctrlKey || e.metaKey) && ws) {
          ws.openInNewTab(deviceRoute(d.id), d.name, e.shiftKey);
          return;
        }
        m.s.openDevice(d);
      }}
      onContextMenu={(e) => {
        e.preventDefault();
        ws?.openDeviceContextMenu(
          {
            id: d.id,
            name: d.name,
            role: d.role,
            address: d.address,
            revision: d.revision,
            active: d.active,
            note: d.note,
            inMaintenance:
              Number.isFinite(maintUntil) && m.s.displayNow < maintUntil,
          },
          e.clientX,
          e.clientY,
        );
      }}
      onKeyDown={(e) => {
        if (e.target !== e.currentTarget) return;
        if (e.key === 'Enter' || e.key === ' ') {
          e.preventDefault();
          m.s.openDevice(d);
        }
      }}
    >
      <td>
        <Checkbox
          aria-label={`Selecionar ${d.name}`}
          checked={m.checked.includes(d.id)}
          onChange={(e) =>
            m.setChecked(
              e.target.checked
                ? [...m.checked, d.id]
                : m.checked.filter((id) => id !== d.id),
            )
          }
        />
      </td>
      <td>
        {d.name}
        {!d.active && <small className="muted"> (inativo)</small>}
      </td>
      <td>
        <EquipmentStateLabel
          device={d}
          now={m.s.displayNow}
          empty={d.active ? '—' : 'Inativo'}
        />
      </td>
      <td>{equipmentType(d.role)}</td>
      <td>{d.group_path || '—'}</td>
      <td>{d.address}</td>
      <td>{d.result?.board || d.radio_summary?.model || '—'}</td>
    </tr>
  );
}
function GroupEditor({ m }: { m: GroupsModel }) {
  const edit = m.edit;
  if (!edit) return null;
  let title = 'Novo grupo';
  if (edit.parent) title = 'Novo subgrupo';
  if (edit.mode === 'rename') title = 'Renomear grupo';
  return (
    <Dialog
      title={title}
      close={() => m.setEdit(undefined)}
      inactive={m.blocked}
    >
      <Field
        layout="form"
        label="Nome do grupo"
        value={edit.name}
        maxLength={80}
        onChange={(e) => m.setEdit({ ...edit, name: e.target.value })}
      />
      <div className="dialog-actions">
        <Button onClick={() => m.setEdit(undefined)} disabled={m.blocked}>
          Cancelar
        </Button>
        <Button
          kind="primary"
          disabled={m.blocked || !edit.name}
          onClick={m.save}
        >
          Salvar
        </Button>
      </div>
    </Dialog>
  );
}
