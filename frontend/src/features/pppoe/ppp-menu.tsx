import { PPPMenuNavigation } from './ppp-menu-navigation';
import { DetailTitle } from '../../shared/ui/DetailTitle';
import { WorkspaceTitle } from '../../shared/ui/WorkspaceTitle';
import { useContext, useEffect, useLayoutEffect, useState } from 'react';
import { PPP_SCREENS } from './ppp-columns';
import { PPPCatalogPanel } from './ppp-catalog-panel';
import { usePPPCatalogRefresh } from './use-ppp-catalog-refresh';
import { SessionRoute } from '../equipment/session-navigation';
import {
  equipmentAPI,
  equipmentMessage,
  type Device,
} from '../equipment/equipment-api';
import { PPPoE } from './pppoe';
import { Button } from '../../shared/ui/Button';
import './ppp-menu.css';
type Props = {
  profile: string;
  activation: string;
  devices: Device[];
  available: boolean;
  openEquipment: (id: string) => void;
  sessionTab?: 'traffic' | 'information' | 'link' | 'history';
  onSessionTabChange?: (
    tab: 'traffic' | 'information' | 'link' | 'history',
  ) => void;
};
export function PPPMenu(p: Props) {
  const menu = useContext(PPPMenuNavigation);
  const screens = PPP_SCREENS.filter(([key]) => key !== 'history');
  const screen =
    menu?.screen && menu.screen !== 'history' ? menu.screen : 'sessions';
  const navigation = useContext(SessionRoute);
  const catalog = usePPPCatalogRefresh(p);
  const screenLabel = screens.find(([key]) => key === screen)?.[1] || '';
  return (
    <>
      <div className="ppp-menu" hidden={navigation?.active}>
        <WorkspaceTitle title={`PPP · ${screenLabel}`} />
        <div className="head">
          <h1 className="grow">PPP · {screenLabel}</h1>
          <Button disabled={!p.available} onClick={catalog.update}>
            Atualizar
          </Button>
        </div>
        <p className="muted">
          Todos os concentradores cadastrados. Para ver um só, use o filtro
          Concentrador ou a aba PPP da ficha dele.
        </p>
        {screens.map(([key]) => (
          <div key={key} hidden={key !== screen}>
            <PPPCatalogPanel
              profile={p.profile}
              activation={p.activation}
              screen={key}
              active={key === screen && !navigation?.active}
              devices={p.devices}
              openEquipment={p.openEquipment}
              refresh={catalog.refresh}
              onCatalogDates={catalog.setDates}
            />
          </div>
        ))}
        {catalog.error && <p role="alert">{catalog.error}</p>}
      </div>
      {navigation?.active && <PPPMenuSession {...p} />}
    </>
  );
}
type SessionProps = Pick<
  Props,
  | 'profile'
  | 'activation'
  | 'openEquipment'
  | 'sessionTab'
  | 'onSessionTabChange'
> & { devices?: Device[] };

export function PPPMenuSession(p: SessionProps) {
  const navigation = useContext(SessionRoute);
  const deviceID = navigation?.target?.device;
  return (
    <PPPMenuSessionBody
      key={JSON.stringify([p.profile, p.activation, deviceID])}
      props={p}
      deviceID={deviceID}
      back={navigation?.back}
    />
  );
}

function PPPMenuSessionBody({
  props: p,
  deviceID,
  back,
}: {
  props: SessionProps;
  deviceID?: string;
  back?: () => void;
}) {
  const setTitle = useContext(DetailTitle);
  const loaded = usePPPMenuDevice(p.profile, p.activation, deviceID);
  const listed = p.devices?.find((device) => device.id === deviceID);
  const device =
    loaded?.device && loaded.device.revision >= (listed?.revision ?? 0)
      ? loaded.device
      : listed;
  const name = device?.name;
  useLayoutEffect(() => {
    if (name) setTitle(name);
    return () => setTitle('');
  }, [setTitle, name]);
  if (loaded?.error) return <p role="alert">{loaded.error}</p>;
  if (!device)
    return (
      <p role="status" className="spin">
        Abrindo…
      </p>
    );
  return (
    <PPPoE
      profile={p.profile}
      activation={p.activation}
      device={device}
      back={() => back?.()}
      openEquipment={p.openEquipment}
      controlledDetailTab={p.sessionTab}
      onDetailTabChange={p.onSessionTabChange}
    />
  );
}

function usePPPMenuDevice(
  profile: string,
  activation: string,
  deviceID?: string,
) {
  const [loaded, setLoaded] = useState<{ device?: Device; error?: string }>();
  useEffect(() => {
    let alive = true;
    if (deviceID)
      void equipmentAPI
        .get(profile, activation, deviceID)
        .then((r) => {
          if (!alive) return;
          if (
            r.code !== 'OK' ||
            r.profile_id !== profile ||
            r.activation_id !== activation ||
            r.data?.device?.id !== deviceID
          )
            setLoaded({
              error: equipmentMessage(
                r.code === 'OK' ? 'PROFILE_CHANGED' : r.code,
              ),
            });
          else setLoaded({ device: r.data.device });
        })
        .catch(() => {
          if (alive) setLoaded({ error: 'Serviço indisponível' });
        });
    return () => {
      alive = false;
    };
  }, [profile, activation, deviceID]);
  return loaded;
}
