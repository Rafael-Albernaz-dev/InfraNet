import {
  useContext,
  type ReactNode,
  useEffect,
  useLayoutEffect,
  useRef,
  useState,
} from 'react';
import {
  EquipmentAccessDetails,
  EquipmentSecondaryActions,
} from '../../features/equipment/equipment-access';
import type { Device } from '../../features/equipment/equipment-api';
import type { RadioReading } from '../../features/equipment/radio-api';
import { EquipmentChain } from '../../features/equipment/equipment-chain';
import { EquipmentInsights } from './equipment-insights';
import { EquipmentReading } from '../../features/equipment/equipment-reading';
import { EquipmentQueryFailure } from '../../features/equipment/equipment-reading-status';
import { driverOwners } from '../../features/equipment/equipment-role-options';
import { EquipmentAccessNotice } from '../../features/equipment/equipment-access-notice';
import { EquipmentSheetHeader } from './equipment-sheet-header';
import type { useEquipmentState } from '../../features/equipment/equipment-state';
import { useSummaryRefresh } from './equipment-summary-refresh';
import {
  equipmentQueryRunning,
  equipmentReadBlocked,
} from './equipment-query-policy';
import { ConfigProvider } from '../../features/equipment/config-provider';
import { ConfigTab } from '../../features/equipment/config-backup';
import { DeviceLogTab } from '../../features/equipment/device-log-tab';
import { SummaryTab } from './equipment-summary-tab';
import { PPPoE } from './pppoe-with-link';
import { DeviceMonitoring } from '../../features/pppoe/device-monitoring';
import { PPPoEReadPanel } from '../../features/pppoe/pppoe-diagnostics';
import { RadioEquipment } from '../../features/radio/radio';
import { RadioRoles } from '../../features/equipment/radio-contract';
import { SessionRoute } from '../../features/equipment/session-navigation';
import { DataBlock } from '../../shared/ui/DataBlock';
import { HeaderActionHost } from '../../shared/ui/HeaderAction';
import { WorkspaceTitle } from '../../shared/ui/WorkspaceTitle';
import { Tabs } from '../../shared/ui/Tabs';
import type { RefreshOpening } from '../../features/equipment/use-refresh-on-open';

export type Props = ReturnType<typeof useEquipmentState> & {
  selected: Device;
  profile: string;
  activation: string;
  connected: boolean;
  locked: boolean;
  onBackReady?: (back?: () => void) => void;
};
const TABS: Record<string, string[]> = {
  concentrator: [
    'Resumo',
    'PPP',
    'Interfaces e saúde',
    'Serviços',
    'Log',
    'Configuração',
    'Acesso',
  ],
  [RadioRoles.ap]: [
    'Resumo',
    'Clientes',
    'Rádio',
    'Interfaces',
    'Log',
    'Configuração',
    'Acesso',
  ],
  [RadioRoles.cpe]: [
    'Resumo',
    'Enlace',
    'Cliente',
    'Roteador',
    'Log',
    'Configuração',
    'Acesso',
  ],
  [RadioRoles.ptp]: ['Resumo', 'Enlace', 'Configuração', 'Acesso'],
  other: ['Resumo', 'Acesso'],
};
function AccessTab({ p }: { p: Props }) {
  return (
    <div className="grid">
      <DataBlock
        title="Acesso"
        source="cadastro local"
        data={{
          state: 'ready',
          content: (
            <>
              <EquipmentAccessDetails {...p} />
              <div className="actions">
                <EquipmentSecondaryActions {...p} />
              </div>
            </>
          ),
        }}
      />
    </div>
  );
}
function HealthTab({ p }: { p: Props }) {
  const [sub, setSub] = useState('Interfaces');
  const blocked = equipmentReadBlocked(p) || !p.selected.fingerprint;
  return (
    <>
      <Tabs
        label="Interfaces e saúde"
        sub
        items={['Interfaces', 'Portas e saúde', 'Monitoramento'].map((s) => [
          s,
          s,
        ])}
        value={sub}
        onChange={setSub}
      />
      {sub === 'Interfaces' ? (
        <>
          {p.selected.result ? (
            <EquipmentReading
              device={p.selected}
              focus={false}
              section="interfaces"
            />
          ) : (
            <DataBlock
              title="Interfaces"
              source="SSH"
              data={{
                state: 'unread',
                action: () => void p.startOperation('query', p.selected),
                disabled: blocked,
              }}
            />
          )}
          <PPPoEReadPanel
            profile={p.profile}
            activation={p.activation}
            device={p.selected}
            observation=""
            rows={[]}
            health
            healthView="uplinks"
            blocked={blocked}
          />
        </>
      ) : sub === 'Monitoramento' ? (
        <DeviceMonitoring
          profile={p.profile}
          activation={p.activation}
          device={p.selected}
        />
      ) : (
        <>
          <EquipmentInsights
            profile={p.profile}
            activation={p.activation}
            device={p.selected}
            blocked={blocked}
          />
        </>
      )}
    </>
  );
}
function PPPSheetTab({
  p,
  tab,
  pppTab,
}: {
  p: Props;
  tab: string;
  pppTab: import('../../features/pppoe/pppoe-state').PPPoETab;
}) {
  const isPPP = tab === 'PPP';
  return (
    <PPPoE
      key={tab}
      initialTab={isPPP ? pppTab : undefined}
      profile={p.profile}
      activation={p.activation}
      device={p.selected}
      section={isPPP ? 'sessions' : 'services'}
      sessionTarget={p.sessionTarget}
      onSessionConsumed={() => p.setSessionTarget(undefined)}
      refreshAvailable={
        p.connected && p.vault && !p.locked && !equipmentQueryRunning(p)
      }
      back={() => p.setDetailOpen(false)}
      openEquipment={p.openById}
    />
  );
}
function SheetContent({
  p,
  tab,
  onTab,
  pppTab,
  onPPP,
}: {
  p: Props;
  tab: string;
  onTab: (tab: string) => void;
  pppTab: import('../../features/pppoe/pppoe-state').PPPoETab;
  onPPP: (tab: import('../../features/pppoe/pppoe-state').PPPoETab) => void;
}) {
  if (tab === 'Configuração') return <ConfigTab />;
  if (tab === 'Acesso') return <AccessTab p={p} />;
  if (tab === 'Log')
    return (
      <DeviceLogTab
        profile={p.profile}
        activation={p.activation}
        device={p.selected}
        connected={p.connected}
      />
    );
  const owner = driverOwners[p.selected.role || ''];
  if (tab === 'Resumo' && owner)
    return (
      <DataBlock
        title="Resumo"
        source="cadastro local"
        data={{ state: 'unbuilt', slice: owner, label: 'Não feito' }}
      />
    );
  if (tab === 'Resumo')
    return (
      <SummaryTab
        p={p}
        onSessions={() => onPPP('sessions')}
        onServers={() => onPPP('servers')}
        onAccess={() => onTab('Acesso')}
      />
    );
  if (tab === 'Interfaces e saúde') return <HealthTab p={p} />;
  if (tab === 'PPP' || tab === 'Serviços')
    return <PPPSheetTab p={p} tab={tab} pppTab={pppTab} />;
  return (
    <DataBlock
      title={tab}
      source="cadastro local"
      data={{
        state: 'unbuilt',
        slice: tab === 'Roteador' ? 'L-ROT' : 'L07-DRV',
      }}
    />
  );
}
function SheetAccessNotice({
  p,
  openAccess,
}: {
  p: Props;
  openAccess: () => void;
}) {
  return (
    <EquipmentAccessNotice
      device={p.selected}
      credentials={p.credentials}
      locked={p.locked}
      now={p.displayNow}
      edit={() => p.setForm(p.selected)}
      openAccess={openAccess}
    />
  );
}

function headerReadingProps(p: Props, read?: RadioReading): Props {
  const device = p.selected;
  if (read?.device_id !== device.id || read.revision !== device.revision)
    return p;
  return {
    ...p,
    selected: {
      ...device,
      radio_summary: { observed_at: read.observed_at, version: read.version },
    },
  };
}

export function EquipmentDetailPane(p: Props) {
  const sessionRoute = useContext(SessionRoute);
  const [pppTab, setPPPTab] =
    useState<import('../../features/pppoe/pppoe-state').PPPoETab>('sessions');
  const { detailSurfaceRef } = p;
  const [tab, setTab] = useEquipmentDetailTab(p, sessionRoute);
  useEffect(() => {
    if (sessionRoute?.returnOrigin === p.selected.id)
      sessionRoute.consumeReturnOrigin?.();
  }, [sessionRoute, p.selected.id]);
  const radioRefreshDecision = useRef<RefreshOpening | undefined>(undefined);
  const [radioActions, setRadioActions] = useState<HTMLDivElement | null>(null);
  const [chainHost, setChainHost] = useState<HTMLDivElement | null>(null);
  const [linkHost, setLinkHost] = useState<HTMLDivElement | null>(null);
  const [headerReading, setHeaderReading] = useState<RadioReading>();
  const device = p.selected,
    role = device.role || 'other';
  const isRadio = [RadioRoles.ap, RadioRoles.cpe, RadioRoles.ptp].some(
    (r) => r === role,
  );
  useSummaryRefresh(p, tab, isRadio || Boolean(driverOwners[role]));
  const back = createEquipmentBack(p);
  useLayoutEffect(() => {
    p.onBackReady?.(back);
    return () => p.onBackReady?.();
  });
  return (
    <EquipmentConfigProvider p={p} open={() => setTab('Configuração')}>
      <section
        ref={detailSurfaceRef}
        tabIndex={-1}
        className="equipment-sheet"
        aria-label="Ficha do equipamento"
      >
        <div hidden={sessionRoute?.active}>
          <WorkspaceTitle title={device.name} />
          <EquipmentSheetHeader
            p={headerReadingProps(p, headerReading)}
            tab={tab}
            isRadio={isRadio}
            back={back}
            setRadioActions={setRadioActions}
          />
          <SheetAccessNotice p={p} openAccess={() => setTab('Acesso')} />
          <div className="chain" ref={setChainHost}>
            {!isRadio && (
              <EquipmentChain
                device={device}
                devices={p.devices}
                open={p.openById}
              />
            )}
          </div>
          {role === RadioRoles.cpe && <div ref={setLinkHost} />}
          <EquipmentQueryFailure state={p} tab={tab} isRadio={isRadio} />
          <Tabs
            label="Ficha do equipamento"
            items={(TABS[role] || TABS.other).map((t) => [t, t])}
            value={tab}
            onChange={setTab}
          />
        </div>
        <HeaderActionHost value={radioActions}>
          {(showsRadio(isRadio, tab) || role === RadioRoles.cpe) && (
            <RadioEquipment
              key={`${p.profile}|${p.activation}|${device.id}|${device.revision}`}
              profile={p.profile}
              activation={p.activation}
              device={device}
              blocked={p.locked || !p.vault || !device.active}
              refreshAvailable={p.connected && p.vault && !p.locked}
              refreshDecision={radioRefreshDecision}
              tab={tab}
              actionHost={radioActions}
              chainHost={chainHost}
              linkHost={linkHost}
              onReading={role === RadioRoles.cpe ? setHeaderReading : undefined}
              devices={p.devices}
              onAccess={() => setTab('Acesso')}
              openEquipment={p.openById}
              openSession={p.openSession}
            />
          )}
          {showsSheet(isRadio, tab) && (
            <SheetContent
              p={p}
              tab={tab}
              onTab={setTab}
              pppTab={pppTab}
              onPPP={(sub) => {
                setPPPTab(sub);
                setTab('PPP');
              }}
            />
          )}
        </HeaderActionHost>
      </section>
    </EquipmentConfigProvider>
  );
}

function createEquipmentBack(p: Props) {
  const { surfaceRef, detailReadRef, detailSurfaceRef, selected: device } = p;
  return () => {
    const inventory = detailSurfaceRef.current?.closest(
      '.equipment-capability',
    );
    surfaceRef.current++;
    detailReadRef.current++;
    p.setDetailOpen(false);
    p.setJob(undefined);
    queueMicrotask(() => {
      const row = Array.from(
        inventory?.querySelectorAll<HTMLElement>('[data-device-id]') || [],
      ).find((element) => element.dataset.deviceId === device.id);
      row?.focus({ preventScroll: true });
    });
  };
}

function EquipmentConfigProvider({
  p,
  open,
  children,
}: {
  p: Props;
  open: () => void;
  children: ReactNode;
}) {
  const { profile, activation, selected, connected, locked, vault } = p;
  return (
    <ConfigProvider
      key={[profile, activation, selected.id].join('|')}
      profile={profile}
      activation={activation}
      device={selected.id}
      source={[
        selected.result?.family,
        selected.result?.version,
        selected.radio_summary?.family,
        selected.radio_summary?.version,
      ].join('|')}
      blocked={!connected || locked || !vault || !selected.active}
      open={open}
    >
      {children}
    </ConfigProvider>
  );
}

function showsRadio(isRadio: boolean, tab: string) {
  return isRadio && tab !== 'Configuração' && tab !== 'Log';
}
function showsSheet(isRadio: boolean, tab: string) {
  return (
    !isRadio ||
    tab === 'Acesso' ||
    tab === 'Roteador' ||
    tab === 'Configuração' ||
    tab === 'Log'
  );
}

function useEquipmentDetailTab(
  p: Props,
  sessionRoute: React.ContextType<typeof SessionRoute>,
) {
  const linked =
    p.sessionTarget?.deviceID === p.selected.id ||
    sessionRoute?.target?.device === p.selected.id;
  const [selected, select] = useState(() => {
    if (linked) return 'PPP';
    if (sessionRoute?.returnOrigin === p.selected.id) return 'Cliente';
    return 'Resumo';
  });
  return [linked ? 'PPP' : selected, select] as const;
}
