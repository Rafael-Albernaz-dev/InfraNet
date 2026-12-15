import type { SessionDetailTab } from '../../shared/session-detail-tabs';
import { OverviewShortcutContext } from '../../shared/overview-shortcut';
import { OverviewFilter } from '../../shared/ui/OverviewFilter';
import { PPPMenuNavigation } from './ppp-menu-navigation';
import { DetailTitle } from '../../shared/ui/DetailTitle';
import { WorkspaceTitle } from '../../shared/ui/WorkspaceTitle';
import { useContext, useLayoutEffect, useRef, useState } from 'react';
import { useScreenRead } from '../../shared/hooks/use-screen-read';
import { useOwnerDocument } from '../../shared/hooks/use-owner-document';
import { SessionLoading } from './pppoe-session-loading';
import { isTransientRead, readMatchesScope } from '../../shared/read-retry';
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
import { pppoeAPI, type PPResult } from '../../platform/wails/presentation';
import './ppp-menu.css';
type Props = {
  profile: string;
  activation: string;
  devices: Device[];
  available: boolean;
  openEquipment: (id: string) => void;
  sessionTab?: SessionDetailTab;
  onSessionTabChange?: (tab: SessionDetailTab) => void;
};
export function PPPMenu(p: Props) {
  const menu = useContext(PPPMenuNavigation);
  const screens = PPP_SCREENS.filter(([key]) => key !== 'history');
  const screen =
    menu?.screen && menu.screen !== 'history' ? menu.screen : 'sessions';
  const navigation = useContext(SessionRoute);
  const showOnline =
    useContext(OverviewShortcutContext) === 'ppp' && screen === 'sessions';
  const catalog = usePPPCatalogRefresh(p);
  const screenLabel = screens.find(([key]) => key === screen)?.[1] || '';
  return (
    <>
      <div className="ppp-menu" hidden={navigation?.active}>
        <WorkspaceTitle title={`PPP · ${screenLabel}`} />
        <div className="head">
          <h1 className="grow">PPP · {screenLabel}</h1>
        </div>
        <p className="muted">
          Todos os concentradores cadastrados. Para ver um só, use o filtro
          Concentrador ou a aba PPP da ficha dele.
        </p>
        {showOnline && <OverviewFilter shortcut="ppp" />}
        {screens.map(([key]) => (
          <div key={key} hidden={key !== screen}>
            <PPPCatalogPanel
              profile={p.profile}
              activation={p.activation}
              screen={key}
              onlyOnline={showOnline && key === 'sessions'}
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
  const [doc, attach] = useOwnerDocument();
  return (
    <div ref={attach}>
      <PPPMenuSessionBody
        key={JSON.stringify([p.profile, deviceID])}
        props={p}
        deviceID={deviceID}
        back={navigation?.back}
        doc={doc}
      />
    </div>
  );
}

function PPPMenuSessionBody({
  props: p,
  deviceID,
  back,
  doc,
}: {
  props: SessionProps;
  deviceID?: string;
  back?: () => void;
  doc?: Document;
}) {
  const navigation = useContext(SessionRoute);
  const setTitle = useContext(DetailTitle);
  const listed = p.devices?.find((device) => device.id === deviceID);
  const { loaded, readStatus } = usePPPMenuDevice(
    p.profile,
    p.activation,
    !listed,
    deviceID,
    doc,
  );
  const device =
    loaded?.device && loaded.device.revision >= (listed?.revision ?? 0)
      ? loaded.device
      : listed;
  const name = device?.name;
  useLayoutEffect(() => {
    if (name) setTitle(name);
    return () => setTitle('');
  }, [setTitle, name]);
  if (loaded?.error && !device) return <p role="alert">{loaded.error}</p>;
  if (!device)
    return (
      <SessionLoading
        login={navigation?.target?.login}
        device="Concentrador"
        tab={p.sessionTab}
        onTab={p.onSessionTabChange}
        readStatus={readStatus}
        back={() => back?.()}
      />
    );
  return (
    <PPPoE
      profile={p.profile}
      activation={p.activation}
      device={device}
      initialCurrent={loaded?.initialCurrent}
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
  prefetchCurrent: boolean,
  deviceID?: string,
  doc?: Document,
) {
  const scope = JSON.stringify([profile, activation, deviceID]);
  const initialCurrent = useRef<Promise<PPResult | undefined>>(undefined);
  const [result, setResult] = useState<{
    scope: string;
    device?: Device;
    error?: string;
    initialCurrent?: Promise<PPResult | undefined>;
  }>();
  const readStatus = useScreenRead({
    doc,
    enabled: Boolean(deviceID && result?.scope !== scope),
    scope,
    cadence: 0,
    retryAfterTimeout: true,
    read: async (current) => {
      if (!deviceID) return;
      if (prefetchCurrent)
        initialCurrent.current ??= pppoeAPI
          .current(profile, activation, deviceID)
          .catch(() => undefined);
      const r = await equipmentAPI
        .get(profile, activation, deviceID)
        .catch(() => undefined);
      if (!current()) return;
      if (isTransientRead(r?.code)) return 'retry';
      if (
        readMatchesScope(r, profile, activation) &&
        r.data?.device?.id === deviceID
      ) {
        setResult({
          scope,
          device: r.data.device,
          initialCurrent: initialCurrent.current,
        });
        return;
      }
      setResult({
        scope,
        error: equipmentMessage(
          r?.code === 'OK'
            ? 'PROFILE_CHANGED'
            : r?.code || 'SERVICE_UNAVAILABLE',
        ),
      });
    },
  });
  return { loaded: result, readStatus };
}
