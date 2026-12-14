import { useContext, useMemo, useState } from 'react';
import { OverviewShortcutContext } from '../../shared/overview-shortcut';
import type { TableRow } from '../../shared/ui/table-model';
import { useScreenRead } from '../../shared/hooks/use-screen-read';
import { readRadioOverview } from '../equipment/overview-radio';
import { RadioRoles } from '../equipment/radio-contract';
import type { Device } from '../equipment/equipment-api';

export type OverviewInventoryScope = {
  profile: string;
  activation: string;
  doc?: Document;
};

function useCpeParents(
  rows: TableRow[],
  devices: Device[],
  scope?: OverviewInventoryScope,
) {
  const key = JSON.stringify([scope?.profile, scope?.activation]);
  const [read, setRead] = useState<{
    key: string;
    links: Map<string, string>;
  }>();
  useScreenRead({
    doc: scope?.doc,
    enabled: Boolean(scope),
    scope: key,
    cadence: 5000,
    read: async (current) => {
      if (!scope) return;
      const ids = new Set(rows.map((row) => row.props['data-device-id']));
      const response = await readRadioOverview(
        devices.filter((device) => ids.has(device.id)),
        scope,
        current,
      );
      if (current()) setRead({ key, links: response.apByCpe });
    },
  });
  return read?.key === key ? read.links : undefined;
}

export function useInventoryOverviewFilter(
  rows: TableRow[],
  devices: Device[],
  scope?: OverviewInventoryScope,
) {
  const shortcut = useContext(OverviewShortcutContext);
  const filter =
    shortcut === 'online' || shortcut === 'outage' || shortcut === 'cpe-offline'
      ? shortcut
      : undefined;
  const cpes = filter === 'cpe-offline';
  const activeRows = useMemo(() => {
    if (!filter) return rows;
    return rows.filter(
      (row) =>
        row.props['data-active'] === true &&
        row.props['data-maintenance'] !== 'true' &&
        (row.props['data-role'] === RadioRoles.cpe) === cpes &&
        row.props['data-pulse'] ===
          (filter === 'online' ? 'ONLINE' : 'OFFLINE'),
    );
  }, [rows, filter, cpes]);
  const links = useCpeParents(activeRows, devices, cpes ? scope : undefined);
  const filteredRows = useMemo(() => {
    if (!cpes || !links?.size) return activeRows;
    const down = new Set(
      rows
        .filter(
          (row) =>
            row.props['data-role'] === RadioRoles.ap &&
            row.props['data-pulse'] === 'OFFLINE' &&
            row.props['data-active'] === true &&
            row.props['data-maintenance'] !== 'true',
        )
        .map((row) => row.props['data-device-id']),
    );
    return activeRows.filter(
      (row) => !down.has(links.get(String(row.props['data-device-id']))),
    );
  }, [activeRows, cpes, links, rows]);
  return { filter, filteredRows };
}
