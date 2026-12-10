import { useRef, useState } from 'react';
import { Button } from '../../shared/ui/Button';
import { Dialog } from '../../shared/ui/Dialog';
import { Select } from '../../shared/ui/Select';
import { equipmentMessage } from '../equipment/equipment-api';
import { equipmentDisplayState } from '../equipment/equipment-access-state';
import { radioAPI, type RadioView } from '../equipment/radio-api';
import { useAPConcentratorOptions } from './ap-concentrator-options';
import type { RadioEquipmentState } from './radio-equipment-state';

type Options = ReturnType<typeof useAPConcentratorOptions>;

export function APConcentratorDialog({
  state,
  close,
  doc,
}: {
  state: RadioEquipmentState;
  doc: Document;
  close: () => void;
}) {
  const { device, apBindings } = state;
  const options = useAPConcentratorOptions(state, doc);
  const [choice, chooseInterface] = useState<string>();
  const links = apBindings.view?.data;
  const destination = apInterfaceDestination(options, links, device.id, choice);
  const save = useAPConcentratorSave(state, close);
  const reason = destinationReason(
    options,
    destination.iface,
    apBindings.view?.code,
  );
  return (
    <Dialog
      title={'Ligar a um concentrador · ' + (device.identity || device.name)}
      close={() => {
        if (!save.busy) close();
      }}
      portal
      wide
      showClose={false}
    >
      <APConcentratorFields
        options={options}
        destination={destination}
        disabled={save.busy}
        chooseInterface={chooseInterface}
        resetInterface={() => chooseInterface(undefined)}
      />
      {reason ? (
        <p className="muted">{reason}</p>
      ) : (
        <DestinationDetails
          destination={destination}
          devices={options.devices || []}
        />
      )}
      {save.error && <p role="alert">{save.error}</p>}
      <div className="foot">
        <Button disabled={save.busy} onClick={close}>
          Cancelar
        </Button>
        <Button
          kind="primary"
          disabled={Boolean(reason) || state.blocked || save.busy}
          onClick={() =>
            void save.link(options.concentrator, destination.iface)
          }
        >
          Ligar
        </Button>
      </div>
    </Dialog>
  );
}

function apInterfaceDestination(
  options: Options,
  links: RadioView | undefined,
  ap: string,
  choice?: string,
) {
  const mappings = new Map(
    links?.interface_aps
      ?.filter((row) => row.concentrator_id === options.concentrator)
      .map((row) => [row.interface, row]),
  );
  const entries = new Map(
    options.entries
      .filter(
        (entry) =>
          entry.interface &&
          !mappings.get(entry.interface)?.ap_ids.includes(ap),
      )
      .map((entry) => [entry.interface!, entry]),
  );
  const suggestions = links?.vlan_suggestions;
  const suggestionFor = (iface: string) => {
    const suggestion = suggestions?.[options.concentrator + '|' + iface];
    return suggestion?.ap_id === ap ? suggestion : undefined;
  };
  const interfaces = [...entries.keys()];
  const iface = choice ?? interfaces.find(suggestionFor) ?? interfaces[0] ?? '';
  return {
    entries,
    iface: entries.has(iface) ? iface : '',
    suggestion: suggestionFor(iface),
    linked: mappings.get(iface)?.ap_ids || [],
  };
}

type Destination = ReturnType<typeof apInterfaceDestination>;

function destinationReason(options: Options, iface: string, linkCode?: string) {
  if (options.inventoryError)
    return 'Falhou a leitura dos concentradores cadastrados.';
  if (!options.devices) return 'Carregando concentradores…';
  if (!options.concentrators.length) return 'Nenhum concentrador cadastrado.';
  const current = options.concentrators.find(
    (d) => d.id === options.concentrator,
  );
  if (!current) return 'O concentrador selecionado saiu da lista.';
  if (!linkCode) return 'Aguardando a leitura das ligações cadastradas.';
  if (linkCode !== 'OK') return 'Falhou a leitura das ligações cadastradas.';
  if (!options.catalogReady) return 'Carregando interfaces PPPoE…';
  if (iface) return '';
  if (options.catalogError) return 'Falhou a leitura das interfaces PPPoE.';
  if (equipmentDisplayState(current) === 'OFFLINE' && !options.entries.length)
    return 'Concentrador OFFLINE, sem interface PPPoE válida na leitura salva.';
  if (!options.entries.length)
    return 'Nenhuma interface PPPoE válida cadastrada neste concentrador.';
  return 'Escolha uma interface PPPoE disponível para este AP.';
}

function APConcentratorFields({
  options,
  destination,
  disabled,
  chooseInterface,
  resetInterface,
}: {
  options: Options;
  destination: Destination;
  disabled: boolean;
  chooseInterface: (iface: string) => void;
  resetInterface: () => void;
}) {
  return (
    <>
      <label className="campo">
        Concentrador
        <Select
          value={options.concentrator}
          disabled={disabled || !options.concentrators.length}
          onChange={(e) => {
            options.chooseConcentrator(e.target.value);
            resetInterface();
          }}
        >
          {!options.concentrators.some(
            (d) => d.id === options.concentrator,
          ) && <option value={options.concentrator}>Selecione</option>}
          {options.concentrators.map((d) => (
            <option key={d.id} value={d.id}>
              {d.identity || d.name} · {d.address} ·{' '}
              {equipmentDisplayState(d) || 'Sem estado'}
            </option>
          ))}
        </Select>
      </label>
      <label className="campo">
        VLAN / interface PPPoE
        <Select
          value={destination.iface}
          disabled={disabled || !destination.entries.size}
          onChange={(e) => chooseInterface(e.target.value)}
        >
          {!destination.iface && <option value="">Selecione</option>}
          {[...destination.entries].map(([iface, server]) => (
            <option key={iface} value={iface}>
              {iface} · VLAN {server.vlan ?? '—'} ·{' '}
              {server.service || server.name}
            </option>
          ))}
        </Select>
      </label>
    </>
  );
}

function DestinationDetails({
  destination,
  devices,
}: {
  destination: Destination;
  devices: NonNullable<Options['devices']>;
}) {
  const names = destination.linked.map((id) => {
    const device = devices.find((entry) => entry.id === id);
    return device?.identity || device?.name || id;
  });
  return (
    <>
      {destination.suggestion && (
        <p className="muted">
          Sugerida: {destination.suggestion.count} clientes deste AP foram
          vistos nesta VLAN.
        </p>
      )}
      {names.length ? (
        <p>
          Já ligados nesta VLAN: <b>{names.join(', ')}</b>. Eles continuam
          ligados.
        </p>
      ) : (
        <p className="muted">Nenhum AP ligado nesta VLAN ainda.</p>
      )}
    </>
  );
}

function useAPConcentratorSave(state: RadioEquipmentState, close: () => void) {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const writing = useRef(false);
  async function link(concentrator: string, iface: string) {
    if (!iface || state.blocked || writing.current) return;
    const { profile, activation, device, apBindings } = state;
    const mapMove = {
      ap_id: device.id,
      concentrator_id: concentrator,
      from_interface: '',
      to_interface: iface,
      revision: 0,
      append: true,
    };
    writing.current = true;
    setBusy(true);
    setError('');
    try {
      const r = await radioAPI.setInterfaceAPs(profile, activation, {
        map_move: mapMove,
      });
      if (r.code !== 'OK') {
        setError(equipmentMessage(r.code));
      } else if (r.profile_id !== profile || r.activation_id !== activation) {
        setError(equipmentMessage('PROFILE_CHANGED'));
      } else {
        apBindings.saved(r);
        close();
      }
    } catch {
      setError(
        'Não foi possível confirmar a gravação. Confira as ligações antes de tentar de novo.',
      );
    } finally {
      writing.current = false;
      setBusy(false);
    }
  }
  return { busy, error, link };
}
