import { useState, type ReactNode } from 'react';
import {
  equipmentMessage,
  type Device,
} from '../features/equipment/equipment-api';
import { ConsoleWorkspaceContext } from '../features/terminal/console-context';
import { TerminalPicker } from '../features/terminal/terminal-picker';
import type { PingScreenTarget } from '../features/terminal/ping-screen';
import {
  consoleAPI,
  type ConsoleWindowTarget,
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
  const ping = async (view: PingScreenTarget, afterClose?: () => void) => {
    const result = await launchConsole(scope, {
      device: view.target.device,
      name: '',
      address: view.address,
      via: view.via,
      ping: view.target,
    });
    try {
      if (result.id && afterClose) await consoleAPI.waitWindow(result.id);
      if (!result.id) setNotice(equipmentMessage(result.code));
    } finally {
      afterClose?.();
    }
  };
  return (
    <ConsoleWorkspaceContext.Provider
      value={{
        pick: () => {
          setNotice('');
          setPicker(true);
        },
        terminal,
        ping,
      }}
    >
      {children}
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
