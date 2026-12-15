import type { ReactNode } from 'react';
import type { PPPEntry } from '../../platform/wails/ppp-catalog';
import { FieldValue } from '../../shared/format/field-value';
import { DeviceLink, SessionLink } from '../../shared/ui/ResourceLink';
import { pppValue } from './ppp-columns';
import { PPPServerAPs } from './ppp-server-aps';
import { pppSpecialCell } from './ppp-special-cell';

export type PPPCellContext = {
  profile: string;
  activation: string;
  highlightInterface?: string;
  openEquipment?: (id: string) => void;
};

function isNonVlanServer(entry: PPPEntry): boolean {
  return (
    entry.kind === 'server' &&
    entry.vlan == null &&
    Boolean(entry.interface) &&
    !/^vlan/i.test(entry.interface || '')
  );
}

function PPPEntryPrimaryLink({
  entry,
  opening,
  open,
}: {
  entry: PPPEntry;
  opening?: boolean;
  open: (e: PPPEntry) => void;
}) {
  return (
    <>
      <SessionLink
        className="row-trigger"
        session={{
          login: entry.name,
          ip: entry.session?.address || '',
          concentratorId: entry.device_id,
          concentratorName: entry.concentrator,
          observationId: entry.observation_id || '',
          rowId: entry.session?.row_id || '',
          cpeId: entry.session?.linked_device_id || undefined,
          online: entry.state !== 'OFFLINE',
        }}
        onOpen={() => open(entry)}
      >
        {entry.name}
      </SessionLink>
      {opening && <span className="state"> Abrindo…</span>}
    </>
  );
}

function PPPServerCell({
  context,
  changed,
  entry,
  column,
  value,
  policy,
}: {
  context: PPPCellContext;
  changed: () => void;
  entry: PPPEntry;
  column: string;
  value: string | number;
  policy: { threshold: number; minimum: number };
}) {
  if (column === 'linked_device' && entry.session?.linked_device_id) {
    return (
      <DeviceLink
        id={entry.session.linked_device_id}
        name={String(value)}
        onOpen={context.openEquipment}
      />
    );
  }
  if (column === 'concentrator' && entry.device_id && value) {
    return (
      <DeviceLink
        id={entry.device_id}
        name={String(value)}
        onOpen={context.openEquipment}
      />
    );
  }
  if (column === 'interface' && context.highlightInterface === entry.interface)
    return (
      <>
        <b>{value}</b> <span className="muted">· interface deste cliente</span>
      </>
    );
  if (column === 'vlan' && isNonVlanServer(entry))
    return <FieldValue reason="Não se aplica a esta interface" />;
  if (column === 'aps' && entry.kind === 'server') {
    if (entry.invalid === true)
      return <span className="st-off">Servidor inválido</span>;
    return <PPPServerAPs entry={entry} context={context} changed={changed} />;
  }
  return pppSpecialCell(entry, column, value, policy) ?? value;
}

/**
 * Renders one PPP catalog table cell with session/device right-click and Ctrl+click links.
 */
export function PPPTableCell({
  context,
  changed,
  entry,
  column,
  primary,
  canOpen,
  opening,
  policy,
  open,
  unavailable,
}: {
  context: PPPCellContext;
  changed: () => void;
  entry: PPPEntry;
  column: string;
  primary: boolean;
  canOpen: boolean;
  opening?: boolean;
  policy: { threshold: number; minimum: number };
  open: (e: PPPEntry) => void;
  unavailable?: ReactNode;
}) {
  if (unavailable) return unavailable;
  if (primary && canOpen)
    return <PPPEntryPrimaryLink entry={entry} opening={opening} open={open} />;
  const value = pppValue(entry, column);
  return (
    <PPPServerCell
      context={context}
      changed={changed}
      entry={entry}
      column={column}
      value={value}
      policy={policy}
    />
  );
}
