import {
  useCallback,
  useContext,
  useEffect,
  useLayoutEffect,
  useRef,
  useState,
  type ReactNode,
} from 'react';
import {
  APClientRoute,
  type APClientTarget,
} from '../../features/radio/ap-client-route';
import {
  RadioAPClient,
  type APClientView,
} from '../../features/radio/radio-ap-client';
import { radioClientName } from '../../features/radio/radio-table-format';
import { equipmentAPI } from '../../features/equipment/equipment-api';
import { radioAPI } from '../../features/equipment/radio-api';
import {
  SessionRoute,
  type LinkedSessionTarget,
} from '../../features/equipment/session-navigation';
import { DetailTitle } from '../../shared/ui/DetailTitle';
import { Button } from '../../shared/ui/Button';
import { WorkspaceTitle } from '../../shared/ui/WorkspaceTitle';

type Scope = { profile: string; activation: string };
type Props = Scope & {
  children: ReactNode;
  openSession: (session: LinkedSessionTarget) => void;
  openEquipment: (id: string) => void;
};

export function APClientWorkspace(p: Props) {
  const scope = `${p.profile}|${p.activation}`;
  const [selection, setSelection] = useState<{
    scope: string;
    target: APClientTarget;
  }>();
  const target = selection?.scope === scope ? selection.target : undefined;
  const session = useContext(SessionRoute);
  const leaveSession = session?.active ? session.leave : undefined;
  const setTarget = useCallback(
    (target: APClientTarget) => {
      leaveSession?.();
      setSelection({ scope, target });
    },
    [scope, leaveSession],
  );
  const open = Boolean(target && !session?.active);
  const close = useCallback(() => setSelection(undefined), []);
  return (
    <APClientRoute.Provider value={setTarget}>
      <div hidden={open}>{p.children}</div>
      {open && target && (
        <ClientOutlet
          {...p}
          key={target.ap + target.interface + target.mac}
          target={target}
          close={close}
        />
      )}
    </APClientRoute.Provider>
  );
}

async function loadAPClient(
  scope: Scope,
  target: APClientTarget,
): Promise<APClientView> {
  const { profile, activation } = scope;
  const [ap, reply] = await Promise.all([
    equipmentAPI.get(profile, activation, target.ap),
    radioAPI.current(profile, activation, target.ap),
  ]);
  if (
    [ap, reply].some(
      (r) =>
        r.code !== 'OK' ||
        r.profile_id !== profile ||
        r.activation_id !== activation,
    )
  ) {
    throw Error('Não foi possível abrir a leitura do AP.');
  }
  const device = ap.data?.device;
  if (!device || device.id !== target.ap) throw Error('AP indisponível.');
  const client = reply.data?.reading?.clients.find(
    (row) => row.mac === target.mac && row.interface === target.interface,
  );
  const observed = client || target.observed;
  if (!observed) throw Error('O cliente não apareceu na última leitura do AP.');
  const interfaceSSID = reply.data?.reading?.interfaces.find(
    (iface) => iface.name === observed.interface,
  )?.ssid;
  return { client: observed, device, profile, activation, interfaceSSID };
}

function useAPClient(scope: Scope, target: APClientTarget) {
  const [view, setView] = useState<APClientView>();
  const [error, setError] = useState('');
  const { profile, activation } = scope;
  useEffect(() => {
    let alive = true;
    void loadAPClient({ profile, activation }, target)
      .then((value) => {
        if (alive) setView(value);
      })
      .catch((reason: unknown) => {
        if (alive)
          setError(
            reason instanceof Error
              ? reason.message
              : 'Não foi possível abrir Cliente no AP.',
          );
      });
    return () => {
      alive = false;
    };
  }, [profile, activation, target]);
  return { view, error };
}

function useClientRouteLabel(
  label: string,
  route: string,
  root: React.RefObject<HTMLDivElement | null>,
  parentName: string | undefined,
  back: () => void,
) {
  const title = useContext(DetailTitle);
  useLayoutEffect(() => {
    title(parentName ? { title: label, parent: parentName, back } : label);
    return () => title('');
  }, [title, label, parentName, back]);
  useEffect(() => {
    const win = root.current?.ownerDocument.defaultView;
    if (!win) return;
    const previous = win.location.hash;
    const hash = '#cliente/' + encodeURIComponent(route);
    win.history.replaceState(null, '', hash);
    return () => {
      if (win.location.hash === hash)
        win.history.replaceState(null, '', previous || '#equipamentos');
    };
  }, [route, root]);
}

function ClientOutlet(
  p: Props & { target: APClientTarget; close: () => void },
) {
  const { view, error } = useAPClient(p, p.target);
  const root = useRef<HTMLDivElement>(null);
  const observed = view?.client || p.target.observed;
  const label = observed ? radioClientName(observed) : 'Cliente no AP';
  useClientRouteLabel(
    observed?.login || label,
    observed?.login || p.target.mac,
    root,
    view?.device.name,
    p.close,
  );
  return (
    <div ref={root} data-route="cliente">
      <WorkspaceTitle title={observed?.login || label} />
      {view ? (
        <RadioAPClient
          client={view.client}
          state={{
            ...view,
            openSession: p.openSession,
            openEquipment: (id) => {
              p.close();
              p.openEquipment(id);
            },
          }}
          back={p.close}
        />
      ) : (
        <>
          <Button onClick={p.close}>Voltar</Button>
          {error ? (
            <p role="alert">{error}</p>
          ) : (
            <p role="status">Abrindo Cliente no AP…</p>
          )}
        </>
      )}
    </div>
  );
}
