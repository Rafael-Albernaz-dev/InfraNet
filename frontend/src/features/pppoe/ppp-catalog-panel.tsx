import { PPPServerAPs } from './ppp-server-aps';
import { PPPExportActions } from './ppp-export-actions';
import { usePPPPageSamples } from './ppp-page-samples';
import { SessionRates } from './session-rate-store';
import type { Device } from '../equipment/equipment-api';
import { PPPServerPolicy } from './ppp-server-policy';
import {
  cloneElement,
  useContext,
  useEffect,
  useState,
  type ReactNode,
} from 'react';
import { SessionRoute } from '../equipment/session-navigation';
import { Button } from '../../shared/ui/Button';
import {
  useWorkspace,
  type WorkspaceActions,
} from '../../shared/workspace-context';
import {
  handlePPPRowClick,
  handlePPPRowContextMenu,
} from './ppp-row-workspace';
import type { DataState } from '../../shared/ui/DataBlock';
import { DataBlock } from '../../shared/ui/DataBlock';
import { DataTable } from '../../shared/ui/DataTable';
import { FieldValue } from '../../shared/format/field-value';
import type { PPPEntry } from '../../platform/wails/ppp-catalog';
import {
  PPP_SCREENS,
  PPP_SESSIONS_FOOTER,
  pppServerMissingValue,
  pppValue,
} from './ppp-columns';
import {
  pppReadingDates,
  pppSessionFreshness,
  type PPPSessionFreshness,
} from './ppp-source-freshness';
import { PPPReadingAge } from './ppp-reading-age';
import { PPPSourceNotices } from './ppp-source-notices';
import { pppSpecialCell } from './ppp-special-cell';
import { PPPSecretsHeader } from './ppp-wallet-ui';
import { usePPPTable, type PPPTableInput } from './use-ppp-table';
type CatalogPanelInput = PPPTableInput & {
  devices?: Device[];
  linkageOnly?: boolean;
  highlightInterface?: string;
  concentratorName?: string;
  openEquipment?: (id: string) => void;
  onCatalogDates?: (dates: Record<string, string>) => void;
};
const noCatalogDates = {};
function canOpenPPPEntry(entry: PPPEntry) {
  if (entry.kind === 'removed' || entry.state === 'REMOVED') return false;
  return Boolean(entry.session && entry.observation_id);
}
function isInactivePPPEntry(entry: PPPEntry) {
  return (
    entry.kind === 'removed' ||
    entry.state === 'REMOVED' ||
    (entry.kind === 'secret' && entry.disabled === true)
  );
}
function resolveCatalogTable(
  loaded: ReturnType<typeof usePPPTable>,
  linkageOnly?: boolean,
) {
  if (!linkageOnly) return loaded;
  const compact = ['interface', 'vlan', 'name', 'online', 'aps'].flatMap((id) =>
    loaded.columns.filter((c) => c.id === id),
  );
  return {
    ...loaded,
    columns: compact,
    preference: {
      ...loaded.preference,
      state: {
        ...loaded.preference.state,
        columns: ['vlan', 'name', 'online', 'aps'],
      },
    },
  };
}

function pppBlockTitle(p: CatalogPanelInput) {
  if (p.linkageOnly)
    return 'VLANs e interfaces PPPoE do ' + (p.concentratorName || p.device);
  if (p.screen === 'profiles') return 'Planos (perfis)';
  return PPP_SCREENS.find(([id]) => id === p.screen)?.[1] || 'PPP';
}

function usePPPCatalogData(
  p: CatalogPanelInput,
  table: ReturnType<typeof usePPPTable>,
) {
  const data = table.result?.data || table.previous?.data;
  const { active, onCatalogDates } = p;
  const catalogDates =
    table.result?.code === 'OK'
      ? (table.result.data?.catalog_dates ?? noCatalogDates)
      : undefined;
  useEffect(() => {
    if (active !== false && catalogDates) onCatalogDates?.(catalogDates);
  }, [active, catalogDates, onCatalogDates]);
  const entries = data?.entries || [];
  const sampled = usePPPPageSamples({
    profile: p.profile,
    activation: p.activation,
    entries,
    active: p.active !== false && p.screen === 'sessions' && !p.device,
  });
  const dates = pppReadingDates(p.screen, entries, data?.catalog_dates);
  const freshness = pppSessionFreshness(p.screen, data?.sources, data?.counts);
  return { entries, sampled, dates, freshness };
}

export function PPPCatalogPanel(p: CatalogPanelInput) {
  const [showRemoved, setShowRemoved] = useState(false);
  const viewingRemoved = p.screen === 'secrets' && showRemoved;
  const activeScreen = viewingRemoved ? 'removed' : p.screen;
  const [owner, setOwner] = useState<Document | null>(null);
  const table = resolveCatalogTable(
    usePPPTable({ ...p, screen: activeScreen }, owner),
    p.linkageOnly,
  );
  const navigation = useContext(SessionRoute);
  const { entries, sampled, dates, freshness } = usePPPCatalogData(p, table);
  const toggleRemoved = () => {
    table.setPage(1);
    setShowRemoved((v) => !v);
  };
  const content = (
    <>
      {' '}
      {sampled.samplers}
      <SessionRates.Provider value={sampled.rates}>
        <PPPTable
          p={p}
          table={table}
          entries={sampled.entries}
          freshness={freshness}
          showRemoved={viewingRemoved}
          onToggleRemoved={toggleRemoved}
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
      </SessionRates.Provider>
    </>
  );
  return (
    <DataBlock
      rootRef={(node) => {
        if (node) setOwner(node.ownerDocument);
      }}
      title={pppBlockTitle(p)}
      source={p.device ? 'SSH' : 'SSH · todos os concentradores'}
      age={
        <PPPReadingAge
          at={freshness.noneFresh ? undefined : dates[0]}
          lastClock={freshness.noneFresh ? freshness.latestClock : undefined}
        />
      }
      readStatus={table.readStatus}
      data={tableData(table, content, entries.length > 0)}
    />
  );
}
function renderPPPTableRow({
  entry,
  p,
  table,
  openingId,
  policy,
  triggerOpen,
  ws,
}: {
  entry: PPPEntry;
  p: CatalogPanelInput;
  table: ReturnType<typeof usePPPTable>;
  openingId: string;
  policy: { threshold: number; minimum: number };
  triggerOpen: (e: PPPEntry) => void;
  ws?: WorkspaceActions;
}) {
  const savedCatalog = table.result?.data || table.previous?.data;
  const completeCatalog =
    Boolean(savedCatalog?.catalog_dates?.[entry.device_id]) &&
    !savedCatalog?.catalog_limited;
  const rowKey = entry.device_id + entry.id;
  const clickable = canOpenPPPEntry(entry);
  const inactive = isInactivePPPEntry(entry);
  const opening = clickable && openingId === rowKey;
  let rowClass: string | undefined;
  if (clickable) rowClass = opening ? 'click opening' : 'click';
  return (
    <tr
      data-row-id={rowKey}
      data-inativa={inactive ? '' : undefined}
      className={rowClass}
      tabIndex={clickable ? 0 : undefined}
      onClick={
        clickable
          ? (ev) => handlePPPRowClick(ev, entry, triggerOpen, ws)
          : undefined
      }
      onContextMenu={
        clickable ? (ev) => handlePPPRowContextMenu(ev, entry, ws) : undefined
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
            unavailable={
              !p.linkageOnly &&
              pppServerMissingValue(entry, c.id, completeCatalog)
            }
          />
        </td>
      ))}
    </tr>
  );
}
function PPPTablePreamble({
  p,
  data,
  freshness,
  showRemoved,
  onToggleRemoved,
  onPolicy,
}: {
  p: CatalogPanelInput;
  data?: NonNullable<ReturnType<typeof usePPPTable>['result']>['data'];
  freshness: PPPSessionFreshness;
  showRemoved: boolean;
  onToggleRemoved: () => void;
  onPolicy: (threshold: number, minimum: number) => void;
}) {
  return (
    <>
      {p.screen === 'sessions' && <PPPSourceNotices freshness={freshness} />}
      {p.screen === 'sessions' && !p.device && (
        <PPPExportActions
          profile={p.profile}
          activation={p.activation}
          counts={freshness.noneFresh ? undefined : data?.counts}
          live={freshness.anyFresh}
        />
      )}
      {p.screen === 'servers' && !p.linkageOnly && (
        <PPPServerPolicy onChange={onPolicy} />
      )}
      {p.screen === 'secrets' && (
        <PPPSecretsHeader
          counts={data?.counts}
          totalFallback={data?.total || 0}
          showRemoved={showRemoved}
          onToggleRemoved={onToggleRemoved}
        />
      )}
      {p.screen === 'l2tp' && <p className="muted">A senha nunca é lida.</p>}
      {data?.catalog_limited && <p role="status">Lista limitada</p>}
    </>
  );
}

function pppEmptyMessage(screen: PPPTableInput['screen'], noneFresh: boolean) {
  if (screen === 'sessions' && noneFresh)
    return () => 'Sem sessões: aguardando leitura nova de um concentrador';
  if (screen === 'l2tp')
    return () => 'Nenhum L2TP secret encontrado neste concentrador';
  return undefined;
}

function PPPTable({
  p,
  table,
  entries,
  freshness,
  showRemoved,
  onToggleRemoved,
  open,
}: {
  p: CatalogPanelInput;
  table: ReturnType<typeof usePPPTable>;
  entries: PPPEntry[];
  freshness: PPPSessionFreshness;
  showRemoved: boolean;
  onToggleRemoved: () => void;
  open: (e: PPPEntry) => void;
}) {
  const [policy, setPolicy] = useState({ threshold: 50, minimum: 5 });
  const ws = useWorkspace();
  const [openingId, setOpeningId] = useState('');
  const data = table.result?.data || table.previous?.data;
  const filters = pppFilters(p.screen, p.linkageOnly);
  if (!p.device) {
    const dupAt = filters.indexOf('duplicates');
    if (dupAt >= 0) filters.splice(dupAt, 0, 'concentrator');
    else filters.push('concentrator');
  }
  const triggerOpen = (e: PPPEntry) => {
    if (!canOpenPPPEntry(e)) return;
    setOpeningId(e.device_id + e.id);
    open(e);
  };
  const emptyMessage = pppEmptyMessage(p.screen, freshness.noneFresh);
  return (
    <>
      <PPPTablePreamble
        p={p}
        data={data}
        freshness={freshness}
        showRemoved={showRemoved}
        onToggleRemoved={onToggleRemoved}
        onPolicy={(threshold, minimum) => setPolicy({ threshold, minimum })}
      />
      <DataTable
        tableId={'ppp-' + p.screen}
        aria-label={PPP_SCREENS.find(([id]) => id === p.screen)?.[1]}
        preference={table.preference}
        service={table.service}
        emptyMessage={emptyMessage}
        filters={filters.map((id) => ({
          id,
          label:
            id === 'last_disconnect_reason'
              ? 'Motivo'
              : table.columns.find((c) => c.id === id)?.label || id,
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
                {p.screen === 'servers' && c.id === 'online'
                  ? 'Clientes online'
                  : c.label}
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {entries.map((e) =>
            cloneElement(
              renderPPPTableRow({
                entry: e,
                p,
                table,
                openingId,
                policy,
                triggerOpen,
                ws,
              }),
              { key: e.device_id + e.id },
            ),
          )}
        </tbody>
      </DataTable>
      <PPPTableFooter screen={p.screen} linkageOnly={p.linkageOnly} />
    </>
  );
}

function PPPTableFooter({
  screen,
  linkageOnly,
}: {
  screen: string;
  linkageOnly?: boolean;
}) {
  return (
    <>
      {screen === 'sessions' && <p className="muted">{PPP_SESSIONS_FOOTER}</p>}
      {linkageOnly && (
        <p className="muted">
          Cada VLAN é ligada aos seus APs uma vez; vale para todos os clientes
          dela. É a mesma lista de PPP › Servidores PPPoE.
        </p>
      )}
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
function isNonVlanServer(entry: PPPEntry): boolean {
  return (
    entry.kind === 'server' &&
    entry.vlan == null &&
    Boolean(entry.interface) &&
    !/^vlan/i.test(entry.interface || '')
  );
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
  unavailable,
}: {
  context: CatalogPanelInput;
  changed: () => void;
  entry: PPPEntry;
  column: string;
  primary: boolean;
  opening?: boolean;
  policy: { threshold: number; minimum: number };
  open: (e: PPPEntry) => void;
  unavailable?: ReactNode;
}) {
  if (unavailable) return unavailable;
  if (primary && canOpenPPPEntry(entry)) {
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
  }
  const value = pppValue(entry, column);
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
