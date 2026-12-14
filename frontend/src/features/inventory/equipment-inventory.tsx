import { useOwnerDocument } from '../../shared/hooks/use-owner-document';
import { useState } from 'react';
import type { Device } from '../equipment/equipment-api';
import { formatClock } from '../equipment/equipment-reading-format';
import {
  networkReasonText,
  type NetworkPulseReading,
} from '../equipment/network-pulse-context';
import type { useEquipmentState } from '../equipment/equipment-state';
import { InventoryBulkDialog } from './inventory-bulk-dialog';
import { InventoryAccessTable } from './inventory-access-table';
import { InventoryExportButton } from './inventory-export';
import { Button } from '../../shared/ui/Button';
import { DataBlock } from '../../shared/ui/DataBlock';
import { ScreenReadStatus } from '../../shared/ui/ScreenReadStatus';
import { StateNotice } from '../../shared/ui/StateNotice';
import {
  collectorClock,
  useCollector,
} from '../access/collector/collector-context';

type Props = ReturnType<typeof useEquipmentState> & {
  profile: string;
  activation: string;
  connected: boolean;
  primaryInHeader: boolean;
  locked: boolean;
  onAdd?: () => void;
};
type InventoryViewMode = 'table' | 'group';

function inventoryViewKey(profile: string) {
  return JSON.stringify(['infradesktop.inv_view', profile]);
}

function readInventoryViewMode(profile: string): InventoryViewMode {
  if (!profile || typeof localStorage === 'undefined') return 'table';
  try {
    return localStorage.getItem(inventoryViewKey(profile)) === 'group'
      ? 'group'
      : 'table';
  } catch {
    return 'table';
  }
}

export function EquipmentInventoryPane(p: Props) {
  const [doc, attachRoot] = useOwnerDocument();
  const [bulk, setBulk] = useState<'block' | 'credential'>();
  const [selectedRows, setSelectedRows] = useState<Record<string, Device>>({});
  const [viewState, setViewState] = useState<{
    profile: string;
    mode: InventoryViewMode;
  }>(() => ({
    profile: p.profile,
    mode: readInventoryViewMode(p.profile),
  }));
  const viewMode =
    viewState.profile === p.profile
      ? viewState.mode
      : readInventoryViewMode(p.profile);
  const setViewMode = (mode: InventoryViewMode) => {
    setViewState({ profile: p.profile, mode });
    if (p.profile && typeof localStorage !== 'undefined') {
      try {
        localStorage.setItem(inventoryViewKey(p.profile), mode);
      } catch {
        // Ignore storage errors.
      }
    }
  };
  const state = { ...p, selectedRows, setSelectedRows };
  const selected = Object.values(selectedRows);
  const { status } = useCollector();
  const collectorStopped = status.selected && !status.connected;
  const starting = !p.ready && !p.listError && p.connected;
  return (
    <section hidden={p.detailOpen} ref={attachRoot}>
      <InventoryHeader
        p={p}
        starting={starting}
        pausedAt={collectorStopped ? collectorClock(status.last_response) : ''}
        viewMode={viewMode}
        setViewMode={setViewMode}
      />
      {selected.length > 0 &&
        selectedActions(selected, p.locked, setBulk, () => setSelectedRows({}))}
      {starting ? (
        <DataBlock
          title="Equipamentos"
          className="inventory-load"
          source="coletor"
          data={{ state: 'loading' }}
          readStatus={p.inventoryRead}
        />
      ) : (
        <ScreenReadStatus
          status={p.inventoryRead}
          operation="Lista de equipamentos"
        />
      )}
      {collectorStopped ? (
        <StateNotice>
          <span className="st-off">
            Coletor sem resposta desde {collectorClock(status.last_response)}.
          </span>{' '}
          A lista mostra os dados recebidos até essa hora e não se atualiza.
          Este computador não coleta. Nenhuma queda é registrada por isso.
        </StateNotice>
      ) : (
        pulseNotice(p.pulseReading)
      )}
      {(p.ready || p.listError || !p.connected) && (
        <InventoryAccessTable
          p={state}
          viewMode={viewMode}
          overviewScope={{ profile: p.profile, activation: p.activation, doc }}
        />
      )}
      {bulk && selected.length > 0 && (
        <InventoryBulkDialog
          mode={bulk}
          profile={p.profile}
          activation={p.activation}
          selected={selected}
          credentials={p.credentials}
          groups={p.groups}
          close={() => setBulk(undefined)}
          applied={() => {
            setBulk(undefined);
            setSelectedRows({});
            p.reload((n) => n + 1);
          }}
        />
      )}
    </section>
  );
}

function InventoryHeader({
  p,
  starting,
  pausedAt,
  viewMode,
  setViewMode,
}: {
  p: Props;
  starting: boolean;
  pausedAt: string;
  viewMode: InventoryViewMode;
  setViewMode: (m: InventoryViewMode) => void;
}) {
  const headerClass = p.inventoryRead.timedOut
    ? 'toolbar inventory-read-failed'
    : 'toolbar inventory-loading-header';
  return (
    <div className={starting ? headerClass : 'toolbar'}>
      <h1 className="grow">Equipamentos</h1>
      {!starting && (
        <>
          <div className="chips" role="group" aria-label="Visão da lista">
            <Button
              data-visao="lista"
              className={viewMode === 'table' ? 'on' : undefined}
              aria-pressed={viewMode === 'table'}
              onClick={() => setViewMode('table')}
            >
              Uma tabela
            </Button>
            <Button
              data-visao="grupo"
              className={viewMode === 'group' ? 'on' : undefined}
              aria-pressed={viewMode === 'group'}
              onClick={() => setViewMode('group')}
            >
              Por grupo
            </Button>
          </div>
          <span className={pausedAt ? 'ch-vivo' : 'ch-vivo on'}>
            <i />
            {pausedAt
              ? `Parada: dados até ${pausedAt}`
              : 'Atualiza sozinha a cada 5 s'}
          </span>
          <InventoryExportButton
            profile={p.profile}
            activation={p.activation}
            disabled={!p.ready || !p.connected}
          />
          <Button
            kind="primary"
            data-add-trigger
            disabled={p.locked || !p.onAdd}
            onClick={p.onAdd}
          >
            Adicionar equipamento
          </Button>
        </>
      )}
    </div>
  );
}

function selectedActions(
  selected: Device[],
  locked: boolean,
  setBulk: (v: 'block' | 'credential') => void,
  clear: () => void,
) {
  return (
    <div className="inventory-selection" role="status">
      <b>
        {selected.length} selecionado{selected.length === 1 ? '' : 's'}
      </b>
      <Button disabled={locked} onClick={() => setBulk('block')}>
        Definir grupo
      </Button>
      <Button disabled={locked} onClick={() => setBulk('credential')}>
        Definir credencial
      </Button>
      <span className="grow" />
      <Button onClick={clear}>Limpar seleção</Button>
    </div>
  );
}

function pulseNotice(reading: NetworkPulseReading) {
  if (reading.network === 'no_response' || reading.network === 'no_edge') {
    const parts = [networkReasonText(reading, formatClock)];
    if (reading.network === 'no_edge' && reading.online > 0) {
      parts.push(
        reading.online === 1
          ? '1 equipamento ainda responde.'
          : `${reading.online} equipamentos ainda respondem.`,
      );
    }
    parts.push(
      'Quem parou de responder fica Sem estado, sem queda registrada.',
    );
    return <StateNotice>{parts.join(' ')}</StateNotice>;
  }
  if (reading.network === 'probe_blocked')
    return (
      <StateNotice>
        Este computador não tem permissão para enviar ping. Estado indisponível.
      </StateNotice>
    );
  return null;
}
