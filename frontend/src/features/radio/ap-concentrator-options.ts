import { useState } from 'react';
import { useScreenRead } from '../../shared/hooks/use-screen-read';
import { equipmentAPI, type Device } from '../equipment/equipment-api';
import { listLinkableInterfaces } from '../equipment/interface-aps-state';
import type { PPPEntry } from '../../platform/wails/presentation';
import type { RadioEquipmentState } from './radio-equipment-state';

export function useAPConcentratorOptions(
  state: RadioEquipmentState,
  doc: Document,
) {
  const { profile, activation } = state;
  const [devices, setDevices] = useState<Device[]>();
  const [inventoryError, setInventoryError] = useState(false);
  const [choice, chooseConcentrator] = useState<string>();
  const concentrators = (devices || []).filter(
    (d) => d.active && d.role === 'concentrator',
  );
  const concentrator = choice ?? concentrators[0]?.id ?? '';
  useScreenRead({
    doc,
    enabled: true,
    scope: JSON.stringify([profile, activation]),
    cadence: 10_000,
    read: async (current) => {
      try {
        const r = await equipmentAPI.list(profile, activation, '', 0, false, {
          all: true,
          role: '',
          block: '',
          block_empty: false,
          model: '',
        });
        if (!current()) return;
        if (
          r.code !== 'OK' ||
          r.profile_id !== profile ||
          r.activation_id !== activation
        ) {
          setInventoryError(true);
          return;
        }
        setDevices(r.data?.devices || []);
        setInventoryError(false);
      } catch {
        if (current()) setInventoryError(true);
      }
    },
  });
  const catalog = useAPConcentratorCatalog({
    profile,
    activation,
    concentrator,
    doc,
  });
  return {
    devices,
    inventoryError,
    concentrators,
    concentrator,
    chooseConcentrator,
    ...catalog,
  };
}

function useAPConcentratorCatalog({
  profile,
  activation,
  concentrator,
  doc,
}: {
  profile: string;
  activation: string;
  concentrator: string;
  doc: Document;
}) {
  const scope = JSON.stringify([profile, activation, concentrator]);
  const [result, setResult] = useState<{
    scope: string;
    entries?: PPPEntry[];
  }>();
  useScreenRead({
    doc,
    enabled: Boolean(concentrator),
    scope,
    cadence: 10_000,
    read: async (current) => {
      try {
        const entries = await listLinkableInterfaces(
          profile,
          activation,
          concentrator,
        );
        if (current()) setResult({ scope, entries });
      } catch {
        if (current()) setResult({ scope });
      }
    },
  });
  const catalog = result?.scope === scope ? result : undefined;
  return {
    catalogReady: catalog !== undefined,
    catalogError: Boolean(catalog && !catalog.entries),
    entries: catalog?.entries || [],
  };
}
