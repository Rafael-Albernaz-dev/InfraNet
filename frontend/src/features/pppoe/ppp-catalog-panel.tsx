import { PPPServerAPs } from './ppp-server-aps';
import { PPPExportActions } from './ppp-export-actions';
import { usePPPPageSamples } from './ppp-page-samples';
import type { Device } from '../equipment/equipment-api';
import { PPPServerPolicy } from './ppp-server-policy';
import { useContext, useState } from 'react';
import { SessionRoute } from '../equipment/session-navigation';
import { readingAge } from '../equipment/equipment-reading-format';
import { Button } from '../../shared/ui/Button';
import type { DataState } from '../../shared/ui/DataBlock';
import { DataBlock } from '../../shared/ui/DataBlock';
import { DataTable } from '../../shared/ui/DataTable';
import type { PPPEntry } from '../../platform/wails/ppp-catalog';
import { PPP_SCREENS, pppValue } from './ppp-columns';
import { usePPPTable, type PPPTableInput } from './use-ppp-table';
type CatalogPanelInput = PPPTableInput & {
  devices?: Device[];
  linkageOnly?: boolean;
  highlightInterface?: string;
  concentratorName?: string;
  openEquipment?: (id: string) => void;
};
function canOpenPPPEntry(entry: PPPEntry) {
  return Boolean(entry.session && entry.observation_id);
}
export function PPPCatalogPanel(p: CatalogPanelInput) {
  const loaded = usePPPTable(p);
  const compact = ['interface', 'vlan', 'name', 'online', 'aps'].flatMap((id) =>
    loaded.columns.filter((c) => c.id === id),
  );
  const table = p.linkageOnly
    ? {
        ...loaded,
        columns: compact,
        preference: {
          ...loaded.preference,
          state: {
            ...loaded.preference.state,
            columns: ['vlan', 'name', 'online', 'aps'],
          },
        },
      }
    : loaded;
  const navigation = useContext(SessionRoute);
  const data = table.result?.data || table.previous?.data;
  const entries = data?.entries || [];
  const sampled = usePPPPageSamples({
    profile: p.profile,
    activation: p.activation,
    entries,
    active: p.active !== false && p.screen === 'sessions' && !p.device,
  });
  const dates = pppReadingDates(p.screen, entries, data?.catalog_dates);
  const content = (
    <>
      {' '}
      {sampled.samplers}
      <PPPTable
        p={p}
        table={table}
        entries={sampled.entries}
        open={(e) => {
          if (!canOpenPPPEntry(e)) return;
          navigation?.open({
            device: e.device_id,
            observation: e.observation_id!,
            row: e.session!.row_id,
            login: e.name,
            originPPP: !p.device,
          });
        }}
      />
    </>
  );
  return (
    <DataBlock
      title={
        p.linkageOnly
          ? 'VLANs e interfaces PPPoE do ' + (p.concentratorName || p.device)
          : PPP_SCREENS.find(([id]) => id === p.screen)?.[1] || 'PPP'
      }
      source={p.device ? 'SSH' : 'SSH · todos os concentradores'}
      age={readingAge(dates[0])}
      data={tableData(table, content, entries.length > 0)}
    />
  );
}
function PPPTableRow({
  entry,
  p,
  table,
  openingId,
  policy,
  triggerOpen,
}: {
  entry: PPPEntry;
  p: CatalogPanelInput;
  table: ReturnType<typeof usePPPTable>;
  openingId: string;
  policy: { threshold: number; minimum: number };
  triggerOpen: (e: PPPEntry) => void;
}) {
  const rowKey = entry.device_id + entry.id;
  const clickable = canOpenPPPEntry(entry);
  const opening = clickable && openingId === rowKey;
  let rowClass: string | undefined;
  if (clickable) rowClass = opening ? 'click opening' : 'click';
  return (
    <tr
      data-row-id={rowKey}
      className={rowClass}
      onClick={
        clickable
          ? (ev) => {
              if (
                (ev.target as HTMLElement).closest('button, a, input, select')
              )
                return;
              triggerOpen(entry);
            }
          : undefined
      }
    >
      {table.columns.map((c, i) => (
        <td key={c.id} data-value={pppValue(entry, c.id)}>
          <PPPTableCell
            entry={entry}
            context={p}
            changed={table.retry}
            column={c.id}
            primary={i === 0}
            opening={opening}
            policy={policy}
            open={triggerOpen}
          />
        </td>
      ))}
    </tr>
  );
}
function PPPTable({
  p,
  table,
  entries,
  open,
}: {
  p: CatalogPanelInput;
  table: ReturnType<typeof usePPPTable>;
  entries: PPPEntry[];
  open: (e: PPPEntry) => void;
}) {
  const [policy, setPolicy] = useState({ threshold: 50, minimum: 5 });
  const [openingId, setOpeningId] = useState('');
  const data = table.result?.data || table.previous?.data;
  const filters = pppFilters(p.screen, p.linkageOnly);
  if (!p.device) filters.push('concentrator');
  const triggerOpen = (e: PPPEntry) => {
    if (!canOpenPPPEntry(e)) return;
    setOpeningId(e.device_id + e.id);
    open(e);
  };
  return (
    <>
      {p.screen === 'sessions' && !p.device && (
        <PPPExportActions
          profile={p.profile}
          activation={p.activation}
          counts={data?.counts}
        />
      )}
      {p.screen === 'servers' && !p.linkageOnly && (
        <PPPServerPolicy
          onChange={(threshold, minimum) => setPolicy({ threshold, minimum })}
        />
      )}
      {p.screen === 'secrets' && (
        <p className="muted">
          Cópia do cadastro mantida pelo SGP no roteador; quem autentica é o
          RADIUS. A senha nunca é lida. O nome do cliente vem do comentário e
          fica só neste computador.
        </p>
      )}
      {p.screen === 'l2tp' && <p className="muted">A senha nunca é lida.</p>}
      {data?.catalog_limited && <p role="status">Lista limitada</p>}
      <DataTable
        tableId={'ppp-' + p.screen}
        aria-label={PPP_SCREENS.find(([id]) => id === p.screen)?.[1]}
        preference={table.preference}
        service={table.service}
        filters={filters.map((id) => ({
          id,
          label: table.columns.find((c) => c.id === id)?.label || id,
          options: (data?.options?.[id] || []).map((value) => ({
            value,
            label: value,
          })),
        }))}
      >
        <thead>
          <tr>
            {table.columns.map((c) => (
              <th key={c.id} data-column={c.id}>
                {c.label}
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {entries.map((e) => (
            <PPPTableRow
              key={e.device_id + e.id}
              entry={e}
              p={p}
              table={table}
              openingId={openingId}
              policy={policy}
              triggerOpen={triggerOpen}
            />
          ))}
        </tbody>
      </DataTable>
    </>
  );
}

function tableData(
  table: ReturnType<typeof usePPPTable>,
  content: React.ReactNode,
  present: boolean,
): DataState {
  if (!table.result)
    return { state: present ? 'refreshing' : 'loading', content };
  if (table.result.code !== 'OK')
    return {
      state: 'failed',
      reason: 'Falhou a leitura salva',
      technical: table.result.code,
      retry: table.retry,
      previous: content,
    };
  return { state: 'ready', content };
}
function pppFilters(screen: PPPTableInput['screen'], linkageOnly = false) {
  if (linkageOnly) return [];
  if (screen === 'sessions')
    return ['state', 'profile', 'vlan', 'service', 'duplicates'];
  if (screen === 'servers') return ['state', 'aps'];
  if (screen === 'secrets')
    return ['profile', 'registration', 'state', 'last_disconnect_reason'];
  return [];
}
function PPPTableCell({
  context,
  changed,
  entry,
  column,
  primary,
  opening,
  policy,
  open,
}: {
  context: CatalogPanelInput;
  changed: () => void;
  entry: PPPEntry;
  column: string;
  primary: boolean;
  opening?: boolean;
  policy: { threshold: number; minimum: number };
  open: (e: PPPEntry) => void;
}) {
  if (primary && canOpenPPPEntry(entry))
    return (
      <>
        <Button
          className="row-trigger"
          onClick={(ev) => {
            ev.stopPropagation();
            open(entry);
          }}
        >
          {entry.name}
        </Button>
        {opening && <span className="state"> Abrindo…</span>}
      </>
    );
  const value = pppValue(entry, column);
  if (column === 'interface' && context.highlightInterface === entry.interface)
    return (
      <>
        <b>{value}</b> <span className="muted">· interface deste cliente</span>
      </>
    );
  if (column === 'aps' && entry.kind === 'server' && entry.invalid !== true)
    return <PPPServerAPs entry={entry} context={context} changed={changed} />;
  if (
    column === 'drop' &&
    entry.drop !== undefined &&
    entry.peak !== undefined &&
    entry.drop >= policy.threshold &&
    entry.peak >= policy.minimum
  )
    return <span className="st-off">{value}</span>;
  if (column === 'state')
    return <span className={pppStateClass(value)}>{value}</span>;
  return value;
}

function pppStateClass(value: string | number) {
  if (value === 'OFFLINE' || value === 'Inválido') return 'st-off';
  if (value === 'ONLINE' || value === 'Válido') return 'st-on';
  return undefined;
}

function pppReadingDates(
  screen: PPPTableInput['screen'],
  entries: PPPEntry[],
  catalog: Record<string, string> | undefined,
) {
  if (screen === 'sessions')
    return entries.flatMap((e) => (e.at ? [e.at] : [])).sort();
  return Object.values(catalog || {}).sort();
}
