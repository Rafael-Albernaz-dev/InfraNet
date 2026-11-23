import { useState } from 'react';
import { Button } from '../../shared/ui/Button';
import { Dialog } from '../../shared/ui/Dialog';
import { StateNotice } from '../../shared/ui/StateNotice';
import {
  radioAPI,
  type APMapDivergence,
  type RadioReading,
} from '../equipment/radio-api';
import { RadioRoles } from '../equipment/radio-contract';
import type { RadioEquipmentState } from './radio-equipment-state';
import { radioMessage } from './radio-messages';

export function APStationNotice({ reading }: { reading: RadioReading }) {
  return (
    <StateNotice>
      Este rádio está em modo estação, conectado a{' '}
      {reading.ap_bssid || 'BSSID não informado'}. A tabela de clientes só
      existe em modo AP. Confira o cadastro (papel) ou o modo no equipamento.
    </StateNotice>
  );
}

export function APMapNotice({ state }: { state: RadioEquipmentState }) {
  const [selected, setSelected] = useState<APMapDivergence>();
  const map = state.radio.view?.ap_map_divergence;
  if (state.device.role !== RadioRoles.ap) return null;
  const receipt = state.mapReceipt;
  return (
    <>
      {receipt && (
        <StateNotice>
          Mapa salvo: {receipt.to_interface} → este AP (revisão{' '}
          {receipt.revision + 1}). O Enlace vincula na próxima ronda.
        </StateNotice>
      )}
      {map?.ap_id === state.device.id && map.revision !== receipt?.revision && (
        <StateNotice>
          {map.matching} de {map.total} clientes deste AP chegam pela{' '}
          {map.to_interface}. O cadastro liga o AP à {map.from_interface}.{' '}
          <Button disabled={state.blocked} onClick={() => setSelected(map)}>
            Corrigir o mapa
          </Button>
        </StateNotice>
      )}
      {selected && (
        <APMapCorrection
          state={state}
          selected={selected}
          close={() => setSelected(undefined)}
        />
      )}
    </>
  );
}

function APMapCorrection({
  state,
  selected,
  close,
}: {
  state: RadioEquipmentState;
  selected: APMapDivergence;
  close: () => void;
}) {
  const [operation] = useState(() => crypto.randomUUID());
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const mapMove = {
    ap_id: selected.ap_id,
    concentrator_id: selected.concentrator_id,
    from_interface: selected.from_interface,
    to_interface: selected.to_interface,
    revision: selected.revision,
    operation_id: operation,
  };
  async function save() {
    setBusy(true);
    setError('');
    try {
      const r = await radioAPI.setInterfaceAPs(
        state.profile,
        state.activation,
        {
          map_move: mapMove,
        },
      );
      if (
        r.code !== 'OK' ||
        r.profile_id !== state.profile ||
        r.activation_id !== state.activation
      ) {
        setError(radioMessage(r.code));
        return;
      }
      state.setMapReceipt(mapMove);
      state.radio.setView((old) =>
        old?.ap_map_divergence?.revision === selected.revision
          ? { ...old, ap_map_divergence: undefined }
          : old,
      );
      close();
    } catch {
      setError('Não foi possível confirmar a correção do mapa.');
    } finally {
      setBusy(false);
    }
  }
  return (
    <Dialog
      title="Corrigir o mapa"
      close={() => {
        if (!busy) close();
      }}
      portal
      showClose={false}
    >
      <p>
        Confirmar a troca da {selected.from_interface} pela{' '}
        {selected.to_interface} no cadastro local?
      </p>
      {error && <StateNotice error>{error}</StateNotice>}
      <div className="actions">
        <Button onClick={close} disabled={busy}>
          Cancelar
        </Button>
        <Button
          kind="primary"
          onClick={() => void save()}
          disabled={busy || state.blocked}
        >
          Confirmar
        </Button>
      </div>
    </Dialog>
  );
}
