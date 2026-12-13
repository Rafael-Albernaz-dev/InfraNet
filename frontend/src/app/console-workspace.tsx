import { useState, type ReactNode } from 'react';
import {
  equipmentAPI,
  equipmentMessage,
  type Device,
} from '../features/equipment/equipment-api';
import {
  DeviceConsoleContext,
  type DeviceConsoleTarget,
} from '../shared/device-console-context';
import { ConsoleWorkspaceContext } from '../features/terminal/console-context';
import { TerminalPicker } from '../features/terminal/terminal-picker';
import type { PingScreenTarget } from '../features/terminal/ping-screen';
import {
  consoleAPI,
  type ConsoleWindowTarget,
  type PingMeasurement,
} from '../platform/wails/console';
import '../features/terminal/console.css';

type Props = {
  scope: { profile: string; activation: string };
  theme: string;
  selected: string;
  children: ReactNode;
};

async function launchConsole(
  scope: Props['scope'],
  target: ConsoleWindowTarget,
) {
  try {
    return await consoleAPI.openWindow(scope.profile, scope.activation, target);
  } catch {
    return { code: 'SERVICE_UNAVAILABLE', id: undefined };
  }
}

async function readPingMeasurements(
  ticket: string,
  receive: (sample: PingMeasurement) => void,
) {
  let version = 0;
  if (!consoleAPI.waitPingMeasurement) return;
  for (;;) {
    const sample = await consoleAPI.waitPingMeasurement(ticket, version);
    if (!sample || sample.version <= version) return;
    version = sample.version;
    receive(sample);
  }
}

async function launchPing(
  scope: Props['scope'],
  view: PingScreenTarget,
  finish: (() => void) | undefined,
  report: (message: string) => void,
  onMeasurement?: (sample: PingMeasurement) => void,
) {
  try {
    const result = await launchConsole(scope, {
      device: view.target.device,
      name: '',
      address: view.address,
      via: view.via,
      ping: view.target,
    });
    if (!result.id) {
      report(equipmentMessage(result.code));
      onMeasurement?.({ version: 0, code: result.code, loss_percent: 0 });
      return;
    }
    if (onMeasurement) await readPingMeasurements(result.id, onMeasurement);
    if (finish) await consoleAPI.waitWindow(result.id);
  } catch {
    report(equipmentMessage('SERVICE_UNAVAILABLE'));
    onMeasurement?.({
      version: 0,
      code: 'SERVICE_UNAVAILABLE',
      loss_percent: 0,
    });
  } finally {
    finish?.();
  }
}

async function pingWorkspaceDevice(
  scope: Props['scope'],
  device: DeviceConsoleTarget,
  report: (message: string) => void,
) {
  try {
    const target = device.address
      ? device
      : (await equipmentAPI.get(scope.profile, scope.activation, device.id))
          .data?.device;
    if (target?.id !== device.id || !target.address) {
      report('Não foi possível localizar o equipamento para o ping.');
      return;
    }
    await launchPing(
      scope,
      { target: { device: device.id }, address: target.address },
      undefined,
      report,
    );
  } catch {
    report(equipmentMessage('SERVICE_UNAVAILABLE'));
  }
}

export function ConsoleWorkspace({ scope, theme, selected, children }: Props) {
  const [picker, setPicker] = useState(false);
  const [recent, setRecent] = useState<string[]>([]);
  const [notice, setNotice] = useState('');
  const terminal = async (
    device: Pick<Device, 'id' | 'name'>,
    user?: string,
  ) => {
    const result = await launchConsole(scope, {
      device: device.id,
      name: device.name,
      user,
    });
    if (!result.id) {
      setNotice(
        result.code === 'LIMIT_EXCEEDED'
          ? 'Já há 4 terminais abertos. Feche um para continuar.'
          : equipmentMessage(result.code),
      );
      return;
    }
    setNotice('');
    setRecent((rows) =>
      [device.id, ...rows.filter((id) => id !== device.id)].slice(0, 8),
    );
    setPicker(false);
  };
  return (
    <ConsoleWorkspaceContext.Provider
      value={{
        pick: () => {
          setNotice('');
          setPicker(true);
        },
        terminal,
        ping: (target, afterClose, measurement) =>
          void launchPing(scope, target, afterClose, setNotice, measurement),
      }}
    >
      <DeviceConsoleContext.Provider
        value={{
          terminal: (device) => void terminal(device),
          ping: (device) => void pingWorkspaceDevice(scope, device, setNotice),
        }}
      >
        {children}
      </DeviceConsoleContext.Provider>
      {notice && !picker && <p role="alert">{notice}</p>}
      {picker && (
        <div data-theme={theme}>
          <TerminalPicker
            {...scope}
            selected={selected}
            recent={recent}
            open={terminal}
            close={() => setPicker(false)}
            notice={notice}
          />
        </div>
      )}
    </ConsoleWorkspaceContext.Provider>
  );
}
