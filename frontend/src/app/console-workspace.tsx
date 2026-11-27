import {
  useCallback,
  useEffect,
  useRef,
  useState,
  type ReactNode,
} from 'react';
import { equipmentAPI, type Device } from '../features/equipment/equipment-api';
import { ConsoleWorkspaceContext } from '../features/terminal/console-context';
import { TerminalPicker } from '../features/terminal/terminal-picker';
import { TerminalScreen } from '../features/terminal/console-screen';
import {
  PingScreen,
  type PingScreenTarget,
} from '../features/terminal/ping-screen';
import '../features/terminal/console.css';

type Props = {
  scope: { profile: string; activation: string };
  viewWindow?: Window | null;
  theme: string;
  selected: string;
  openEquipment: (id: string) => void;
  children: ReactNode;
};
type View = { device: Device; user?: string };

function useTerminalRoute(scope: Props['scope'], win: Props['viewWindow']) {
  const [view, setView] = useState<View>();
  const previous = useRef('');
  const open = useCallback(
    (device: Device, user?: string) => {
      if (!win) return;
      previous.current = win.location.hash;
      win.history.pushState(
        null,
        '',
        '#terminal/' + encodeURIComponent(device.id),
      );
      setView({ device, user });
    },
    [win],
  );
  const close = useCallback(() => {
    win?.history.replaceState(null, '', previous.current || '#equipamentos');
    setView(undefined);
  }, [win]);

  useEffect(() => {
    if (!win) return;
    let active = true;
    const restore = async () => {
      const id = win.location.hash.match(/^#terminal\/([a-z0-9-]+)$/i)?.[1];
      if (!id) {
        setView(undefined);
        return;
      }
      try {
        const response = await equipmentAPI.get(
          scope.profile,
          scope.activation,
          id,
        );
        if (
          active &&
          win.location.hash === '#terminal/' + id &&
          response.data?.device
        ) {
          setView({ device: response.data.device });
        }
      } catch {
        if (active) close();
      }
    };
    void restore();
    win.addEventListener('popstate', restore);
    return () => {
      active = false;
      win.removeEventListener('popstate', restore);
    };
  }, [scope.profile, scope.activation, close, win]);

  return { view, open, close };
}

export function ConsoleWorkspace({
  scope,
  viewWindow: win,
  theme,
  selected,
  openEquipment,
  children,
}: Props) {
  const [picker, setPicker] = useState(false);
  const [recent, setRecent] = useState<string[]>([]);
  const route = useTerminalRoute(scope, win);
  const [ping, setPing] = useState<{
    view: PingScreenTarget;
    restore: string;
    afterClose?: () => void;
  }>();
  useEffect(() => {
    if (!ping || !win) return;
    const restore = () => {
      if (win.location.hash.startsWith('#ping/')) return;
      setPing(undefined);
      ping.afterClose?.();
    };
    win.addEventListener('popstate', restore);
    return () => win.removeEventListener('popstate', restore);
  }, [ping, win]);

  const launchPing = (view: PingScreenTarget, afterClose?: () => void) => {
    if (!win) return;
    const restore = win.location.hash;
    win.history.pushState(
      null,
      '',
      '#ping/' + encodeURIComponent(view.address),
    );
    setPing({ view, restore, afterClose });
  };
  const closePing = () => {
    if (!ping || !win) return;
    win.history.replaceState(null, '', ping.restore || '#equipamentos');
    setPing(undefined);
    ping.afterClose?.();
  };
  const launch = (device: Device, user?: string) => {
    setRecent((rows) =>
      [device.id, ...rows.filter((id) => id !== device.id)].slice(0, 8),
    );
    setPicker(false);
    route.open(device, user);
  };
  return (
    <ConsoleWorkspaceContext.Provider
      value={{
        pick: () => setPicker(true),
        terminal: launch,
        ping: launchPing,
      }}
    >
      <div hidden={Boolean(route.view || ping)}>{children}</div>
      {route.view && (
        <div className="console-surface" data-theme={theme}>
          <TerminalScreen
            key={route.view.device.id}
            scope={scope}
            device={route.view.device}
            alternate={route.view.user}
            close={route.close}
            openDevice={() => {
              route.close();
              openEquipment(route.view!.device.id);
            }}
          />
        </div>
      )}
      {ping && (
        <div className="console-surface" data-theme={theme}>
          <PingScreen scope={scope} ping={ping.view} close={closePing} />
        </div>
      )}
      {picker && (
        <div data-theme={theme}>
          <TerminalPicker
            {...scope}
            selected={selected}
            recent={recent}
            open={launch}
            close={() => setPicker(false)}
          />
        </div>
      )}
    </ConsoleWorkspaceContext.Provider>
  );
}
