import { useState } from 'react';
import { useOwnerDocument } from '../../shared/hooks/use-owner-document';
import { useScreenRead } from '../../shared/hooks/use-screen-read';
import {
  pppCatalogAPI,
  type PPPEntry,
} from '../../platform/wails/presentation';
import { Button } from '../../shared/ui/Button';
import { DataBlock, type DataState } from '../../shared/ui/DataBlock';
import { DeviceLink } from '../../shared/ui/ResourceLink';
import { KeyValues } from '../../shared/ui/KeyValues';
import type { Device } from './equipment-api';
import { equipmentType } from './equipment-layout';
import { readingAge } from './equipment-reading-format';
import { RadioRoles } from './radio-contract';

type LinkedQuery = {
  profile: string;
  activation: string;
  deviceId: string;
};

type LinkedResult =
  | { status: 'loading' }
  | { status: 'error'; technical: string }
  | {
      status: 'ready';
      apDevices: Record<string, string>;
      apNames: string[];
      cpeCount: number;
      fetchedAt: string;
    };

type LinkedState = {
  key: string;
  result: LinkedResult;
};

async function fetchAllPPPEntries(
  q: LinkedQuery,
  screen: 'servers' | 'sessions',
  isAlive: () => boolean,
): Promise<{ ok: true; entries: PPPEntry[] } | { ok: false; code: string }> {
  const entries: PPPEntry[] = [];
  const seenCursors = new Set<string>();
  let cursor = '';
  for (;;) {
    if (!isAlive()) return { ok: false, code: 'CANCELLED' };
    const res = await pppCatalogAPI.list(
      q.profile,
      q.activation,
      q.deviceId,
      {
        screen,
        search: '',
        filters: {},
        sort: '',
        desc: false,
        page_size: 200,
      },
      cursor,
    );
    if (!isAlive()) return { ok: false, code: 'CANCELLED' };
    if (
      res.code !== 'OK' ||
      res.profile_id !== q.profile ||
      res.activation_id !== q.activation
    )
      return { ok: false, code: res.code || 'UNAVAILABLE' };
    const pageEntries = res.data?.entries || [];
    entries.push(...pageEntries);
    const next = res.data?.next_cursor || '';
    if (!next || seenCursors.has(next) || pageEntries.length === 0) {
      return { ok: true, entries };
    }
    seenCursors.add(next);
    cursor = next;
  }
}

function extractServerAPRefs(entries: PPPEntry[], selfId: string) {
  const apDevices: Record<string, string> = {};
  const apNames = new Set<string>();
  for (const entry of entries) {
    for (const [id, name] of Object.entries(entry.ap_devices || {})) {
      if (id && id !== selfId && name) apDevices[id] = name;
    }
    for (const name of entry.aps || []) {
      if (name) apNames.add(name);
    }
  }
  return {
    apDevices,
    apNames: Array.from(apNames),
  };
}

function countLinkedCPEs(entries: PPPEntry[]): number {
  const cpeSet = new Set<string>();
  for (const row of entries) {
    const linked = row.session?.linked_device_name;
    if (linked) cpeSet.add(linked);
  }
  return cpeSet.size;
}

function resolveLinkedDevices(
  apDeviceIds: string[],
  apNames: string[],
  devices: Device[],
  selfId: string,
): Device[] {
  const seen = new Set<string>();
  const resolved: Device[] = [];
  const addDevice = (eq: Device | undefined) => {
    if (
      !eq ||
      eq.id === selfId ||
      eq.role === RadioRoles.cpe ||
      seen.has(eq.id)
    ) {
      return;
    }
    seen.add(eq.id);
    resolved.push(eq);
  };
  for (const id of apDeviceIds) {
    addDevice(devices.find((d) => d.id === id));
  }
  for (const name of apNames) {
    addDevice(
      devices.find(
        (d) => d.name === name || d.identity === name || d.address === name,
      ),
    );
  }
  return resolved;
}

function useLinkedEquipment(
  profile: string,
  activation: string,
  device: Device,
) {
  const [state, setState] = useState<LinkedState>();
  const [doc, attachRoot] = useOwnerDocument();
  const key = JSON.stringify([profile, activation, device.id, device.revision]);
  const { retry } = useScreenRead({
    doc,
    enabled: Boolean(profile && device.role === 'concentrator'),
    scope: key,
    cadence: 10_000,
    read: async (isAlive) => {
      const query: LinkedQuery = { profile, activation, deviceId: device.id };
      await Promise.all([
        fetchAllPPPEntries(query, 'servers', isAlive),
        fetchAllPPPEntries(query, 'sessions', isAlive),
      ])
        .then(([serversRes, sessionsRes]) => {
          if (!isAlive()) return;
          if (!serversRes.ok) {
            setState({
              key,
              result: { status: 'error', technical: serversRes.code },
            });
            return;
          }
          if (!sessionsRes.ok) {
            setState({
              key,
              result: { status: 'error', technical: sessionsRes.code },
            });
            return;
          }
          const refs = extractServerAPRefs(serversRes.entries, device.id);
          setState({
            key,
            result: {
              status: 'ready',
              apDevices: refs.apDevices,
              apNames: refs.apNames,
              cpeCount: countLinkedCPEs(sessionsRes.entries),
              fetchedAt: new Date().toISOString(),
            },
          });
        })
        .catch((err: unknown) => {
          if (!isAlive()) return;
          const technical = err instanceof Error ? err.message : 'UNAVAILABLE';
          setState({ key, result: { status: 'error', technical } });
        });
    },
  });

  const result: LinkedResult =
    state?.key === key ? state.result : { status: 'loading' };
  return { result, retry, attachRoot };
}

function LinkedDevicesList({
  devices,
  unresolved,
  openEquipment,
}: {
  devices: Device[];
  unresolved: [string, string][];
  openEquipment: (id: string) => void;
}) {
  if (!devices.length && !unresolved.length) {
    return <span title="Nenhum equipamento cadastrado atrás deste">—</span>;
  }
  return (
    <div className="ligados12">
      {devices.map((eq) => {
        const online = eq.pulse?.state === 'ONLINE';
        const roleLabel = equipmentType(eq.role);
        return (
          <DeviceLink
            key={eq.id}
            className="lin-btn"
            id={eq.id}
            name={eq.name}
            device={{
              id: eq.id,
              name: eq.name,
              address: eq.address,
              role: eq.role,
              revision: eq.revision,
              active: eq.active,
              note: eq.note,
              inMaintenance: Boolean(eq.maintenance),
            }}
            title={`${roleLabel} · ${online ? 'ONLINE' : eq.pulse?.state || 'Sem estado'}`}
            onOpen={openEquipment}
          >
            {eq.name} <span className="muted">· {roleLabel}</span>{' '}
            <span className={online ? 'st-on' : 'st-off'}>●</span>
          </DeviceLink>
        );
      })}
      {unresolved.map(([id, name]) => (
        <DeviceLink
          key={id}
          id={id}
          name={name}
          className="lin-btn"
          as="link"
          onOpen={openEquipment}
          title="AP vinculado · estado ainda indisponível"
        />
      ))}
    </div>
  );
}

export function EquipmentLinkedCard(p: {
  profile: string;
  activation: string;
  device: Device;
  devices: Device[];
  openEquipment: (id: string) => void;
  onViewCPEs: () => void;
}) {
  const { result, retry, attachRoot } = useLinkedEquipment(
    p.profile,
    p.activation,
    p.device,
  );
  let data: DataState;
  let age = '';
  if (result.status === 'loading') {
    data = { state: 'loading' };
  } else if (result.status === 'error') {
    data = {
      state: 'failed',
      reason: 'Não foi possível carregar os equipamentos ligados',
      technical: result.technical,
      retry,
    };
  } else {
    age = readingAge(result.fetchedAt);
    const linkedDevices = resolveLinkedDevices(
      Object.keys(result.apDevices),
      result.apNames,
      p.devices,
      p.device.id,
    );
    data = {
      state: 'ready',
      content: (
        <>
          <KeyValues
            rows={[
              [
                'APs e equipamentos',
                <LinkedDevicesList
                  key="aps"
                  devices={linkedDevices}
                  unresolved={Object.entries(result.apDevices).filter(
                    ([id]) => !linkedDevices.some((device) => device.id === id),
                  )}
                  openEquipment={p.openEquipment}
                />,
              ],
              [
                'CPEs',
                result.cpeCount ? (
                  `${result.cpeCount} vinculadas`
                ) : (
                  <span title="Nenhuma CPE vinculada">—</span>
                ),
                result.cpeCount ? (
                  <Button className="link-control" onClick={p.onViewCPEs}>
                    Ver
                  </Button>
                ) : undefined,
              ],
            ]}
          />
        </>
      ),
    };
  }
  return (
    <DataBlock
      rootRef={attachRoot}
      title="Equipamentos ligados"
      note="Pela cadeia e pelos APs ligados em PPP › Servidores PPPoE. Um clique abre a ficha."
      source="cadastro local"
      age={age}
      data={data}
    />
  );
}
