import { PPPMenuNavigation } from './ppp-menu-navigation';
import { DetailTitle } from '../../shared/ui/DetailTitle';
import { WorkspaceTitle } from '../../shared/ui/WorkspaceTitle';
import { useContext, useEffect, useLayoutEffect, useState } from 'react';
import { PPP_SCREENS } from './ppp-columns';
import { PPPCatalogPanel } from './ppp-catalog-panel';
import { usePPPCatalogRefresh } from './use-ppp-catalog-refresh';
import { SessionRoute } from '../equipment/session-navigation';
import { equipmentAPI, type Device } from '../equipment/equipment-api';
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
export function PPPMenuSession(
  p: Pick<
    Props,
    | 'profile'
    | 'activation'
    | 'openEquipment'
    | 'sessionTab'
    | 'onSessionTabChange'
  >,
) {
  const navigation = useContext(SessionRoute);
  const target = navigation?.target;
  const setTitle = useContext(DetailTitle);
  const [loaded, setLoaded] = useState<{ device?: Device; error?: string }>();
  const targetDevice = target?.device;
  useEffect(() => {
    let alive = true;
    if (targetDevice)
      void equipmentAPI
        .get(p.profile, p.activation, targetDevice)
        .then((r) => {
          if (!alive) return;
          if (
            r.code !== 'OK' ||
            r.profile_id !== p.profile ||
            r.activation_id !== p.activation ||
            r.data?.device?.id !== targetDevice
          )
            setLoaded({
              error: 'Não foi possível abrir o concentrador da sessão',
            });
          else setLoaded({ device: r.data.device });
        })
        .catch(() => {
          if (alive) setLoaded({ error: 'Serviço indisponível' });
        });
    return () => {
      alive = false;
    };
  }, [p.profile, p.activation, targetDevice]);
  useLayoutEffect(() => {
    if (loaded?.device) setTitle(loaded.device.name);
    return () => setTitle('');
  }, [setTitle, loaded]);
  if (!loaded?.device)
    return (
      <p
        role={loaded?.error ? 'alert' : 'status'}
        className={loaded?.error ? undefined : 'spin'}
      >
        {loaded?.error || 'Abrindo…'}
      </p>
    );
  return (
    <PPPoE
      profile={p.profile}
      activation={p.activation}
      device={loaded.device}
      back={() => navigation?.back()}
      openEquipment={p.openEquipment}
      controlledDetailTab={p.sessionTab}
      onDetailTabChange={p.onSessionTabChange}
    />
  );
}
