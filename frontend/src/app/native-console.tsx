import { useEffect, useMemo, useState } from 'react';
import { equipmentAPI, type Device } from '../features/equipment/equipment-api';
import { PingScreen } from '../features/terminal/ping-screen';
import { TerminalScreen } from '../features/terminal/console-screen';
import {
  consoleAPI,
  type ConsoleWindowTarget,
} from '../platform/wails/console';
import { workspaceAPI } from '../platform/wails/presentation';
import { deviceRoute } from '../shared/workspace-context';

type Props = {
  route: string;
  profile: string;
  activation: string;
  theme: string;
};

type View = { target: ConsoleWindowTarget; device?: Device };
export function NativeConsole({ route, profile, activation, theme }: Props) {
  const [view, setView] = useState<View>();
  const [error, setError] = useState(false);
  useEffect(() => {
    if (!profile || !activation) return;
    let active = true;
    const load = async () => {
      const ticket = new URLSearchParams(route.split('?')[1]).get('ticket');
      if (!ticket) throw Error('missing console ticket');
      const target = await consoleAPI.windowData(ticket, profile, activation);
      if (!target) throw Error('console window expired');
      const device = target.ping
        ? undefined
        : (await equipmentAPI.get(profile, activation, target.device)).data
            ?.device;
      if (!target.ping && !device) throw Error('console equipment unavailable');
      if (active) setView({ target, device });
    };
    void load().catch(() => {
      if (active) setError(true);
    });
    return () => {
      active = false;
    };
  }, [route, profile, activation]);
  const close = () => {
    void consoleAPI.closeWindow();
  };
  const scope = { profile, activation };
  const ping = useMemo(() => {
    const target = view?.target;
    if (!target?.ping) return undefined;
    return {
      target: target.ping,
      address: target.address || '',
      via: target.via || '',
    };
  }, [view]);
  return (
    <div className="console-surface" data-theme={theme}>
      {ping && <PingScreen scope={scope} ping={ping} close={close} />}
      {view?.device && (
        <TerminalScreen
          scope={scope}
          device={view.device}
          alternate={view.target.user}
          close={close}
          openDevice={() => {
            void workspaceAPI.openWindow(deviceRoute(view.target.device));
          }}
        />
      )}
      {!view && (
        <p role={error ? 'alert' : 'status'}>
          {error
            ? 'Não foi possível carregar o console.'
            : 'Carregando console…'}
        </p>
      )}
    </div>
  );
}
