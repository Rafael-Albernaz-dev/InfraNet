import { useEffect, useState } from 'react';
import { Dialog } from '../../shared/ui/Dialog';
import { Button } from '../../shared/ui/Button';
import { equipmentType } from '../equipment/equipment-layout';
import {
  equipmentAPI,
  equipmentMessage,
  type Device,
} from '../equipment/equipment-api';
import { RadioCodes } from '../equipment/radio-contract';
import { terminalBlock } from './terminal-device';

type PickerProps = {
  profile: string;
  activation: string;
  selected: string;
  notice?: string;
  recent: string[];
  open: (device: Device, user?: string) => void;
  close: () => void;
};

function useTerminalDevices(profile: string, activation: string) {
  const [devices, setDevices] = useState<Device[]>();
  const [error, setError] = useState('');
  useEffect(() => {
    let active = true;
    let busy = false;
    const read = async () => {
      if (busy) return;
      busy = true;
      try {
        const response = await equipmentAPI.list(
          profile,
          activation,
          '',
          0,
          false,
          { all: true, role: '', block: '', block_empty: false, model: '' },
        );
        if (!active) return;
        setError(response.code === 'OK' ? '' : equipmentMessage(response.code));
        if (response.code === 'OK') setDevices(response.data?.devices || []);
      } catch {
        if (active) setError('Não foi possível atualizar a lista.');
      } finally {
        busy = false;
      }
    };
    void read();
    const timer = setInterval(() => void read(), 10_000);
    return () => {
      active = false;
      clearInterval(timer);
    };
  }, [profile, activation]);
  return { devices, error };
}

export function TerminalPicker(p: PickerProps) {
  const { devices, error } = useTerminalDevices(p.profile, p.activation);
  const [search, setSearch] = useState('');
  const [id, select] = useState<string>();
  const [alternate, setAlternate] = useState(false);
  const [user, setUser] = useState('');
  const matches = filterDevices(devices || [], search);
  const selectedId = id ?? p.selected;
  const device = matches.find((row) => row.id === selectedId);
  const submit = (e: React.FormEvent) => {
    e.preventDefault();
    if (device && !terminalBlock(device))
      p.open(device, alternate ? user.trim() : undefined);
  };
  return (
    <Dialog title="Abrir terminal" close={p.close} showClose={false} wide>
      <form className="console-picker" onSubmit={submit}>
        <p className="muted">Escolha o equipamento ao qual deseja conectar.</p>
        <input
          placeholder="Buscar por nome, IP ou tipo"
          aria-label="Buscar por nome, IP ou tipo"
          value={search}
          onChange={(event) => setSearch(event.target.value)}
        />
        {(error || p.notice) && <p role="alert">{error || p.notice}</p>}
        <div className="console-device-list">
          <DeviceChoices
            devices={matches}
            current={p.selected}
            recent={p.recent}
            picked={selectedId}
            select={select}
          />
          {devices && !matches.length && <p>Nenhum equipamento encontrado.</p>}
          {!devices && !error && <p role="status">Carregando equipamentos…</p>}
        </div>
        <fieldset>
          <legend>Entrar com</legend>
          <label>
            <input
              type="radio"
              name="terminal-auth"
              checked={!alternate}
              onChange={() => setAlternate(false)}
            />
            A credencial cadastrada do equipamento{' '}
            <span className="muted">· sem digitar senha</span>
          </label>
          <label>
            <input
              type="radio"
              name="terminal-auth"
              checked={alternate}
              onChange={() => setAlternate(true)}
            />
            Outro usuário{' '}
            <span className="muted">
              · a senha é pedida no terminal e nunca é guardada
            </span>
          </label>
          {alternate && (
            <input
              aria-label="Nome do usuário"
              value={user}
              maxLength={128}
              onChange={(event) => setUser(event.target.value)}
              placeholder="Nome do usuário"
            />
          )}
        </fieldset>
        <div className="actions">
          <Button onClick={p.close}>Cancelar</Button>
          <Button
            kind="primary"
            type="submit"
            disabled={
              !device ||
              Boolean(terminalBlock(device)) ||
              (alternate && !user.trim())
            }
          >
            Abrir terminal
          </Button>
        </div>
      </form>
    </Dialog>
  );
}

function filterDevices(devices: Device[], search: string) {
  const words = search.trim().toLocaleLowerCase().split(/\s+/);
  return devices.filter((device) => {
    const value = [device.name, device.address, equipmentType(device.role)]
      .join(' ')
      .toLocaleLowerCase();
    return words.every((word) => value.includes(word));
  });
}

type Choices = {
  devices: Device[];
  current: string;
  recent: string[];
  picked: string;
  select: (id: string) => void;
};

function DeviceChoices({ devices, current, recent, picked, select }: Choices) {
  const groups = [
    { name: 'Ficha aberta', rows: devices.filter((d) => d.id === current) },
    {
      name: 'Abertos por último',
      rows: devices.filter((d) => d.id !== current && recent.includes(d.id)),
    },
    {
      name: 'Todos',
      rows: devices.filter((d) => d.id !== current && !recent.includes(d.id)),
    },
  ];
  return groups
    .filter(({ rows }) => rows.length)
    .map(({ name, rows }) => (
      <div key={name} role="group" aria-label={name}>
        <div className="console-device-group">{name}</div>
        {rows.map((device) => (
          <DeviceChoice
            key={device.id}
            device={device}
            checked={picked === device.id}
            select={select}
          />
        ))}
      </div>
    ));
}

function DeviceChoice({
  device,
  checked,
  select,
}: {
  device: Device;
  checked: boolean;
  select: (id: string) => void;
}) {
  const reason = terminalBlock(device);
  const refused = device.access_failure?.code === RadioCodes.REMOTE_AUTH_FAILED;
  return (
    <label className="console-device-option">
      <input
        type="radio"
        name="terminal-device"
        checked={checked}
        disabled={Boolean(reason)}
        onChange={() => select(device.id)}
      />
      <b>{device.name}</b>
      <span className="muted">
        {device.address} · {equipmentType(device.role)}
      </span>
      <small>
        {reason ||
          (refused ? 'Senha recusada: entre com outro usuário' : 'SSH')}
      </small>
    </label>
  );
}
