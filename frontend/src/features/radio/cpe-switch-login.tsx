import { useEffect, useState } from 'react';
import { Button } from '../../shared/ui/Button';
import { Dialog } from '../../shared/ui/Dialog';
import { Select } from '../../shared/ui/Select';
import {
  radioAPI,
  type RadioClient,
  type RadioLink,
} from '../equipment/radio-api';
import { radioMessage } from './radio-messages';
import { equipmentAPI, type Device } from '../equipment/equipment-api';

type SwitchTarget = {
  profile: string;
  activation: string;
  revision: number;
  onLinked: (link: RadioLink) => void;
  onDevice?: (device: Device) => void;
};
type Props = { target: SwitchTarget; link: RadioLink; close: () => void };

function useAvailableLogins({ profile, activation }: SwitchTarget, ap: string) {
  const [clients, setClients] = useState<RadioClient[]>();
  const [error, setError] = useState('');
  useEffect(() => {
    let alive = true;
    void radioAPI
      .current(profile, activation, ap)
      .then((result) => {
        if (!alive) return;
        if (
          result.code !== 'OK' ||
          result.profile_id !== profile ||
          result.activation_id !== activation
        ) {
          setError(radioMessage(result.code));
          return;
        }
        setClients(
          (result.data?.reading?.clients || []).filter(
            (client) => !client.cpe_id && client.session && client.login,
          ),
        );
      })
      .catch(() => {
        if (alive) setError('Não foi possível carregar os logins do AP.');
      });
    return () => {
      alive = false;
    };
  }, [profile, activation, ap]);
  return { clients, error };
}

export function SwitchCPELogin(p: Props) {
  const { target, link, close } = p;
  const { clients, error: loadError } = useAvailableLogins(target, link.ap_id);
  const [selected, select] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [operation] = useState(() => crypto.randomUUID());
  const candidate = clients?.find(
    (client) => client.session?.row_id === selected,
  );
  async function confirm() {
    if (!candidate?.session) return;
    setBusy(true);
    setError('');
    try {
      await switchLogin(p, candidate.session, operation);
    } catch (reason) {
      setError(
        reason instanceof Error
          ? reason.message
          : 'Não foi possível confirmar o novo login.',
      );
    } finally {
      setBusy(false);
    }
  }
  return (
    <Dialog
      portal
      title="Trocar login"
      close={() => {
        if (!busy) close();
      }}
    >
      {!clients && !loadError && <p role="status">Buscando logins no AP…</p>}
      {clients?.length === 0 && (
        <p>Nenhum login sem vínculo apareceu na leitura do AP.</p>
      )}
      {clients && clients.length > 0 && (
        <LoginChoices
          clients={clients}
          value={selected}
          disabled={busy}
          onChange={select}
        />
      )}
      {(error || loadError) && <p role="alert">{error || loadError}</p>}
      <Button
        kind="primary"
        disabled={!candidate || busy}
        onClick={() => void confirm()}
      >
        Confirmar novo login
      </Button>
    </Dialog>
  );
}

function LoginChoices({
  clients,
  value,
  disabled,
  onChange,
}: {
  clients: RadioClient[];
  value: string;
  disabled: boolean;
  onChange: (value: string) => void;
}) {
  return (
    <label>
      Login do cliente
      <Select
        value={value}
        disabled={disabled}
        onChange={(event) => onChange(event.target.value)}
      >
        <option value="">Selecione</option>
        {clients.map((client) => (
          <option key={client.session?.row_id} value={client.session?.row_id}>
            {client.login}
          </option>
        ))}
      </Select>
    </label>
  );
}

async function switchLogin(
  { target, link, close }: Props,
  session: NonNullable<RadioClient['session']>,
  operation: string,
) {
  const { profile, activation } = target;
  const result = await radioAPI.switchLogin(
    profile,
    activation,
    {
      device_id: session.concentrator_id,
      observation_id: session.observation_id,
      row_id: session.row_id,
    },
    {
      operation_id: operation,
      revision: target.revision,
      pair: {
        concentrator_id: link.concentrator_id,
        login: link.login,
        cpe_id: link.cpe_id,
      },
    },
  );
  if (result.profile_id !== profile || result.activation_id !== activation)
    throw Error('O perfil mudou.');
  if (result.code !== 'OK' || !result.data?.link)
    throw Error(radioMessage(result.code));
  target.onLinked(result.data.link);
  const device = await equipmentAPI
    .get(profile, activation, link.cpe_id)
    .catch(() => undefined);
  if (
    device?.code === 'OK' &&
    device.profile_id === profile &&
    device.activation_id === activation &&
    device.data?.device?.id === link.cpe_id
  ) {
    target.onDevice?.(device.data.device);
  }
  close();
}
