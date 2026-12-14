import { useState, type ReactNode } from 'react';
import { Button } from '../../shared/ui/Button';
import { DataBlock } from '../../shared/ui/DataBlock';
import { DataTable } from '../../shared/ui/DataTable';
import { DeviceLink } from '../../shared/ui/ResourceLink';
import { deviceRoute, useWorkspace } from '../../shared/workspace-context';
import { overviewShortcutRoute } from '../../shared/overview-shortcut';
import { eventRoute } from '../../shared/event-navigation';
import type { Device } from '../../features/equipment/equipment-api';
import { equipmentDisplayState } from '../../features/equipment/equipment-access-state';
import { formatDate } from '../../features/equipment/network-format';
import { eventDestination } from '../../features/monitoring/event-actions';
import {
  eventTitle,
  eventWhenText,
} from '../../features/monitoring/events-format';
import { formatMbps } from '../../features/monitoring/monitoring-series-format';
import { PPPReadingAge } from '../../features/pppoe/ppp-reading-age';
import { recentPoolSample } from '../../features/pppoe/pppoe-pool-samples';
import { poolRows } from '../../features/concentrator/concentrator-fields';
import { RadioRoles } from '../../features/equipment/radio-contract';
import { OverviewChart } from './overview-charts';
import {
  overviewDevices,
  useOverview,
  type OverviewScope,
} from './overview-data';

type Snapshot = ReturnType<typeof useOverview>;
type Inventory = ReturnType<typeof overviewDevices>;
type TableRow = { id: string; cells: ReactNode[] };

const columnSizes: Record<string, string> = {
  Quando: 'time',
  Uso: 'usage',
  Online: 'count',
  Offline: 'count',
};

function OverviewTable({
  title,
  source,
  columns,
  rows,
  at,
  empty,
  note,
}: {
  title: string;
  source: string;
  columns: string[];
  rows?: TableRow[];
  at?: string;
  empty: string;
  note?: string;
}) {
  return (
    <DataBlock
      title={title}
      source={source}
      age={<PPPReadingAge at={at} />}
      note={note}
      data={
        !rows?.length
          ? { state: 'empty', message: rows ? empty : '—' }
          : {
              state: 'ready',
              content: (
                <DataTable plain className="table-compact" aria-label={title}>
                  <thead>
                    <tr>
                      {columns.map((column) => (
                        <th key={column} data-size={columnSizes[column]}>
                          {column}
                        </th>
                      ))}
                    </tr>
                  </thead>
                  <tbody>
                    {rows.map(({ id, cells }) => (
                      <tr key={id}>
                        {cells.map((cell, i) => (
                          <td
                            key={columns[i]}
                            title={typeof cell === 'string' ? cell : undefined}
                          >
                            {cell}
                          </td>
                        ))}
                      </tr>
                    ))}
                  </tbody>
                </DataTable>
              ),
            }
      }
    />
  );
}

function deviceLink(device: Device) {
  return <DeviceLink id={device.id} name={device.name} />;
}

function customerCount(device: Device) {
  return device.pppoe?.online ?? device.radio_summary?.clients ?? '—';
}

function DeviceIssues({ summary, inv }: { summary: Snapshot; inv: Inventory }) {
  const ws = useWorkspace();
  const at = summary?.at;
  const aps = new Map(inv.infra.map((d) => [d.id, d]));
  return (
    <div className="grid three-column-grid">
      <OverviewTable
        title="Equipamentos fora do ar"
        source="ping do coletor"
        at={at}
        columns={['Equipamento', 'Desde', 'Clientes']}
        empty="Todos os equipamentos respondem"
        rows={
          inv.seen
            ? inv.offline.map((d) => ({
                id: d.id,
                cells: [
                  deviceLink(d),
                  formatDate(d.pulse?.since || ''),
                  customerCount(d),
                ],
              }))
            : undefined
        }
      />
      <OverviewTable
        title="CPEs sem resposta"
        source="ping do coletor"
        at={at}
        columns={['CPE', 'Login', 'AP', 'Desde']}
        empty="Nenhuma CPE sem resposta"
        note="CPEs de AP fora do ar aparecem junto do AP."
        rows={
          summary?.devices && inv.cpes.some((d) => equipmentDisplayState(d))
            ? inv.cpeOffline.map((d) => {
                const ap = aps.get(summary.apByCpe?.get(d.id) || '');
                return {
                  id: d.id,
                  cells: [
                    deviceLink(d),
                    d.cpe_login?.login || '—',
                    ap ? deviceLink(ap) : '—',
                    <PPPReadingAge at={d.pulse?.since} />,
                  ],
                };
              })
            : undefined
        }
      />
      <OverviewTable
        title="Eventos críticos e em curso"
        source="Eventos"
        at={at}
        columns={['Quando', 'O que', 'Onde']}
        empty="Nenhum evento crítico ou em curso nas últimas 24 h"
        rows={summary?.events?.map((row) => {
          const destination = eventDestination(row);
          return {
            id: destination.id || destination.label,
            cells: [
              row.state === 'open' ? 'Em curso' : eventWhenText(row),
              destination.id && ws?.openRoute ? (
                <Button
                  className="link-control"
                  onClick={() => ws.openRoute?.(eventRoute(destination))}
                >
                  {eventTitle(row)}
                </Button>
              ) : (
                eventTitle(row)
              ),
              row.device || '—',
            ],
          };
        })}
      />
    </div>
  );
}

function limitEntry(
  id: string,
  label: string,
  value: number | undefined,
  hint: string,
): TableRow[] {
  if (value != null && Number.isFinite(value)) {
    if (value < 70) return [];
    return [
      {
        id,
        cells: [
          label,
          <>
            <meter min={0} max={100} value={value} high={90} optimum={50} />{' '}
            {Math.round(value)} %
          </>,
        ],
      },
    ];
  }
  return [{ id, cells: [label, <span title={hint}>—</span>] }];
}

function occupancy(
  used: string | number | undefined,
  size: string | number | undefined,
) {
  if (used == null || used === '' || !size || Number(size) <= 0)
    return undefined;
  return (100 * Number(used)) / Number(size);
}

function capacityRows(scope: OverviewScope, summary: Snapshot, inv: Inventory) {
  const pools = inv.concentrators.flatMap((device) => {
    const sample = recentPoolSample({
      ...scope,
      deviceId: device.id,
      revision: device.revision,
    });
    if (!sample)
      return limitEntry(
        device.id + '|pools',
        `Pools · ${device.name}`,
        undefined,
        'Sem leitura recente de uso e tamanho dos pools',
      );
    return poolRows(sample).flatMap((pool) =>
      limitEntry(
        device.id + '|pools|' + pool.name,
        `Pool ${pool.name} · ${device.name}`,
        occupancy(pool.count, pool.size),
        'Esta leitura não informa uso ou tamanho do pool',
      ),
    );
  });
  const aps = inv.infra
    .filter((device) => device.role === RadioRoles.ap)
    .flatMap((device) => {
      const count = device.radio_summary?.clients;
      const limit = summary?.apLimits?.get(device.id);
      const suffix =
        count == null ? '' : ` · ${count}${limit ? ' de ' + limit : ''}`;
      return limitEntry(
        device.id + '|clients',
        `Clientes no AP · ${device.name}${suffix}`,
        occupancy(count, limit),
        'Sem leitura de clientes ou limite cadastrado para o AP',
      );
    });
  return pools.concat(aps);
}

function limitRows(scope: OverviewScope, summary: Snapshot, inv: Inventory) {
  const deviceRows = inv.infra.flatMap((device) => {
    const health = device.monitoring;
    const cpu = device.live?.cpu ?? health?.cpu;
    const total = health?.total_memory;
    const free = health?.free_memory;
    const memory = total && free != null ? (1 - free / total) * 100 : undefined;
    const metrics: [string, number | undefined][] = [
      ['CPU', cpu],
      ['Memória', memory],
    ];
    return metrics.flatMap(([name, value]) =>
      value != null && value >= 70
        ? [
            {
              id: `${device.id}|${name}`,
              cells: [
                `${name} · ${device.name}`,
                <>
                  <meter
                    min={0}
                    max={100}
                    value={value}
                    high={90}
                    optimum={50}
                  />{' '}
                  {Math.round(value)} %
                </>,
              ],
            },
          ]
        : [],
    );
  });
  return capacityRows(scope, summary, inv).concat(deviceRows);
}

function OverviewContext({
  summary,
  inv,
  scope,
}: {
  summary: Snapshot;
  inv: Inventory;
  scope: OverviewScope;
}) {
  return (
    <div className="grid three-column-grid">
      <DataBlock
        title="Manutenções"
        source=""
        data={{ state: 'unbuilt', slice: 'L-MANUT' }}
      />
      <OverviewTable
        title="Perto do limite"
        source="coleta local"
        at={summary?.at}
        columns={['O quê', 'Uso']}
        rows={summary?.devices ? limitRows(scope, summary, inv) : undefined}
        empty="Nenhum uso observado acima de 70 %"
      />
      <OverviewTable
        title="Concentradores"
        source="SSH"
        at={summary?.at}
        columns={['Concentrador', 'Estado', 'Online', 'Offline']}
        empty="Nenhum concentrador cadastrado"
        rows={
          summary?.devices
            ? inv.concentrators.map((d) => ({
                id: d.id,
                cells: [
                  deviceLink(d),
                  equipmentDisplayState(d) || '—',
                  d.pppoe?.online ?? '—',
                  d.pppoe?.offline ?? '—',
                ],
              }))
            : undefined
        }
      />
    </div>
  );
}

function overviewCards(summary: Snapshot, inv: Inventory, rate?: number) {
  const offline = inv.offline.map((d) => d.name).join(' · ');
  const cpesKnown = inv.cpes.some((d) => equipmentDisplayState(d));
  const main = inv.concentrators[0];
  const ppp = summary?.ppp;
  const eventTotal = summary?.eventTotal;
  return [
    {
      label: 'Equipamentos',
      number: inv.seen ? `${inv.online} de ${inv.infra.length}` : '—',
      sub: 'online agora',
      route: overviewShortcutRoute('online'),
    },
    {
      label: 'Fora do ar',
      number: inv.seen ? inv.offline.length : '—',
      sub: offline,
      route: overviewShortcutRoute('outage'),
      tone: offline ? 'error' : '',
    },
    {
      label: 'CPEs sem resposta',
      number: cpesKnown ? inv.cpeOffline.length : '—',
      sub: cpesKnown ? `de ${inv.cpes.length} CPEs` : '',
      route: overviewShortcutRoute('cpe-offline'),
      tone: inv.cpeOffline.length ? 'warning' : '',
    },
    {
      label: 'Clientes PPPoE',
      number: ppp?.online ?? '—',
      sub: ppp ? `online · ${ppp.offline} offline` : '',
      route: overviewShortcutRoute('ppp'),
    },
    {
      label: 'Eventos críticos',
      number: eventTotal ?? '—',
      sub: 'críticos ou em curso',
      route: overviewShortcutRoute('events'),
      tone: eventTotal ? 'warning' : '',
    },
    { label: 'Manutenções', number: '—' },
    {
      label: 'Link principal',
      number: formatMbps(rate),
      route: main
        ? deviceRoute(main.id, 'Monitoramento', 'Tráfego')
        : undefined,
    },
  ];
}

function OverviewCounts({
  summary,
  inv,
  rate,
  navigate,
}: {
  summary: Snapshot;
  inv: Inventory;
  rate?: number;
  navigate: (route: string) => void;
}) {
  const cards = overviewCards(summary, inv, rate);
  return (
    <div className="metric-strip" data-live={Boolean(summary)}>
      {cards.map(({ label, number, sub, route, tone }) => {
        const content = (
          <>
            <span>{label}</span>
            <b>{number}</b>
            {sub && <small title={sub}>{sub}</small>}
          </>
        );
        return route ? (
          <Button
            key={label}
            className="metric-card"
            data-tone={tone}
            onClick={() => navigate(route)}
          >
            {content}
          </Button>
        ) : (
          <div className="metric-card" key={label}>
            {content}
          </div>
        );
      })}
    </div>
  );
}

export function OverviewPage(scope: OverviewScope) {
  const [root, setRoot] = useState<HTMLDivElement | null>(null);
  const [rate, setRate] = useState<{ id?: string; value?: number }>();
  const summary = useOverview(scope, root);
  const inv = overviewDevices(summary?.devices, summary?.apByCpe);
  const main = inv.concentrators[0];
  const ws = useWorkspace();
  return (
    <div ref={setRoot}>
      <div className="head">
        <h1 className="grow">Visão geral</h1>
        {summary && (
          <span className="ch-vivo on">
            <i />
            Ao vivo · números a cada 5 s
          </span>
        )}
      </div>
      <OverviewCounts
        summary={summary}
        inv={inv}
        rate={main && rate?.id === main.id ? rate?.value : undefined}
        navigate={(route) => ws?.openRoute?.(route)}
      />
      <div className="grid chart-grid">
        <OverviewChart
          scope={scope}
          devices={main ? [main] : []}
          kind="traffic"
          onRate={(value) => setRate({ id: main?.id, value })}
        />
        <OverviewChart
          scope={scope}
          devices={inv.concentrators}
          kind="sessions"
        />
      </div>
      <div className="sp10" />
      <DeviceIssues summary={summary} inv={inv} />
      <div className="sp10" />
      <OverviewContext summary={summary} inv={inv} scope={scope} />
    </div>
  );
}
