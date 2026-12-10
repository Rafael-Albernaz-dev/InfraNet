import { createContext, useCallback, useEffect, useState } from 'react';
import { useScreenActive } from '../../shared/screen-visibility';
import {
  stationKey,
  useAPStationSignals,
  type SignalScope,
} from '../equipment/use-ap-station-signals';
import type {
  APStation,
  APStationSignal,
  PPRow,
} from '../../platform/wails/pppoe-types';

export const SessionSignals = createContext<
  Record<string, APStationSignal> | undefined
>(undefined);

const rowSelector = 'tbody tr[data-ap-station]';
const emptyStations: APStation[] = [];

export function sessionStation(row?: PPRow) {
  if (
    !row?.ap_station?.mac ||
    !row.ap_station.bssid ||
    !row.ap_station.interface ||
    row.state === 'OFFLINE'
  )
    return undefined;
  return stationKey(row.ap_station);
}

function observeStations(
  table: HTMLTableElement,
  publish: (stations: APStation[]) => void,
) {
  const view = table.ownerDocument.defaultView;
  if (!view?.IntersectionObserver) return;
  const visible = new Map<Element, string>();
  const observed = new Set<Element>();
  const update = () => {
    const keys = [...new Set(visible.values())].sort();
    publish(keys.map((key) => JSON.parse(key) as APStation));
  };
  const observer = new view.IntersectionObserver((changes) => {
    for (const { target, isIntersecting, intersectionRatio } of changes) {
      const key = target.getAttribute('data-ap-station');
      if (
        isIntersecting &&
        intersectionRatio > 0 &&
        key &&
        observed.has(target)
      )
        visible.set(target, key);
      else visible.delete(target);
    }
    update();
  });
  const reconcile = () => {
    const rows = new Set<Element>(table.querySelectorAll(rowSelector));
    for (const node of observed) {
      if (rows.has(node)) {
        if (visible.has(node))
          visible.set(node, node.getAttribute('data-ap-station')!);
        continue;
      }
      observer.unobserve(node);
      visible.delete(node);
      observed.delete(node);
    }
    for (const row of rows) {
      if (observed.has(row)) continue;
      observer.observe(row);
      observed.add(row);
    }
    update();
  };
  const mutations = new view.MutationObserver(reconcile);
  mutations.observe(table, {
    subtree: true,
    childList: true,
    attributes: true,
    attributeFilter: ['data-ap-station'],
  });
  reconcile();
  return () => {
    mutations.disconnect();
    observer.disconnect();
  };
}

export function usePPPSignalViewport(scope: SignalScope, enabled: boolean) {
  const active = useScreenActive();
  const [table, setTable] = useState<HTMLTableElement | null>(null);
  const [stations, setStations] = useState(emptyStations);
  useEffect(() => {
    if (!table || !enabled || !active) return;
    return observeStations(table, (next) => {
      setStations((old) =>
        JSON.stringify(old) === JSON.stringify(next) ? old : next,
      );
    });
  }, [table, enabled, active]);
  const values = useAPStationSignals(
    scope,
    enabled && active && table ? stations : emptyStations,
    table?.ownerDocument,
  );
  const tableRef = useCallback(
    (node: HTMLTableElement | null) => setTable(node),
    [],
  );
  return { tableRef, values };
}
