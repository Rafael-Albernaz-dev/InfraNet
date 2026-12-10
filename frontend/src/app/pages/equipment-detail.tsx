import { RetainedPanels } from '../../shared/ui/RetainedPanels';
import {
  useContext,
  type Dispatch,
  type ReactNode,
  type SetStateAction,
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
import { EquipmentQueryFailure } from '../../features/equipment/equipment-reading-status';
import {
  DEVICE_TABS as TABS,
  driverOwners,
} from '../../features/equipment/equipment-role-options';
import { EquipmentAccessNotice } from '../../features/equipment/equipment-access-notice';
import { EquipmentSheetHeader } from './equipment-sheet-header';
import type { useEquipmentState } from '../../features/equipment/equipment-state';
import { useSummaryRefresh } from './equipment-summary-refresh';
import { equipmentReadBlockReason } from './equipment-query-policy';
import { ConfigProvider } from '../../features/equipment/config-provider';
import { ConfigTab } from '../../features/equipment/config-backup';
import { SummaryTab } from './equipment-summary-tab';
import { PPPoE } from './pppoe-with-link';
import { RadioEquipment } from '../../features/radio/radio';
import { RadioRoles } from '../../features/equipment/radio-contract';
import { SessionRoute } from '../../features/equipment/session-navigation';
import { DataBlock } from '../../shared/ui/DataBlock';
import { HeaderActionHost } from '../../shared/ui/HeaderAction';
import { WorkspaceTitle } from '../../shared/ui/WorkspaceTitle';
import { Tabs } from '../../shared/ui/Tabs';
import { deviceRoute, TabNavContext } from '../../shared/workspace-context';
import type { RefreshOpening } from '../../features/equipment/use-refresh-on-open';
import type { PPPoETab } from '../../features/pppoe/pppoe-state';
import { useSheetTabState } from './equipment-sheet-tab-state';
import {
  ConcentratorFirewallTab,
  ConcentratorInterfacesTab,
  ConcentratorLicenseSection,
  ConcentratorIPTab,
  ConcentratorMonitoringTab,
  ConcentratorSistemaTab,
  EquipmentLogSection,
} from './concentrator-tabs';

export type Props = ReturnType<typeof useEquipmentState> & {
  selected: Device;
  profile: string;
  activation: string;
  connected: boolean;
  locked: boolean;
  retainedTab?: string;
  retainedSubTab?: string;
  retainedActive?: boolean;
  onBackReady?: (back?: () => void) => void;
  onCloseDetail?: () => void;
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
      {p.selected.role === 'concentrator' && p.selected.result && (
        <ConcentratorLicenseSection p={p} />
      )}
    </div>
  );
}

function PPPSheetTab({
  p,
  pppTab,
  onPPPSubTab,
}: {
  p: Props;
  pppTab: PPPoETab;
  onPPPSubTab: (next: PPPoETab) => void;
}) {
  return (
    <PPPoE
      key="PPP"
      initialTab={pppTab}
      controlledTab={pppTab}
      onTabChange={onPPPSubTab}
      profile={p.profile}
      activation={p.activation}
      device={p.selected}
      section="sessions"
      sessionTarget={p.sessionTarget}
      onSessionConsumed={() => p.setSessionTarget(undefined)}
      readBlockReason={equipmentReadBlockReason(p)}
      back={() => p.setDetailOpen(false)}
      openEquipment={p.openById}
    />
  );
}

function SheetContent({
  p,
  tab,
  subTab,
  onTab,
  onSubTab,
  pppTab,
  onPPP,
}: {
  p: Props;
  tab: string;
  subTab: string;
  onTab: (tab: string) => void;
  onSubTab: (next: string) => void;
  pppTab: PPPoETab;
  onPPP: (tab: PPPoETab) => void;
}) {
  if (tab === 'Configuração') return <ConfigTab />;
  if (tab === 'Acesso') return <AccessTab p={p} />;
  if (tab === 'Log')
    return <EquipmentLogSection p={p} subTab={subTab} onSubTab={onSubTab} />;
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
  if (tab === 'Interfaces')
    return (
      <ConcentratorInterfacesTab p={p} subTab={subTab} onSubTab={onSubTab} />
    );
  if (tab === 'IP')
    return <ConcentratorIPTab p={p} subTab={subTab} onSubTab={onSubTab} />;
  if (tab === 'Firewall')
    return (
      <ConcentratorFirewallTab p={p} subTab={subTab} onSubTab={onSubTab} />
    );
  if (tab === 'Sistema')
    return (
      <ConcentratorSistemaTab
        p={p}
        subTab={subTab}
        onSubTab={onSubTab}
        openAccess={() => onTab('Acesso')}
      />
    );
  if (tab === 'Monitoramento')
    return (
      <ConcentratorMonitoringTab p={p} subTab={subTab} onSubTab={onSubTab} />
    );
  if (tab === 'PPP')
    return (
      <PPPSheetTab
        p={p}
        pppTab={pppTab}
        onPPPSubTab={(next) => onSubTab(next)}
      />
    );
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
      radio_summary: {
        ...device.radio_summary,
        observed_at: read.observed_at,
        version: read.version,
      },
    },
  };
}

function SheetHeaderBlock({
  p,
  headerReading,
  tab,
  isRadio,
  back,
  setRadioActions,
  setChainHost,
  setLinkHost,
  allowedTabs,
  setTab,
}: {
  p: Props;
  headerReading?: RadioReading;
  tab: string;
  isRadio: boolean;
  back: () => void;
  setRadioActions: Dispatch<SetStateAction<HTMLDivElement | null>>;
  setChainHost: (el: HTMLDivElement | null) => void;
  setLinkHost: (el: HTMLDivElement | null) => void;
  allowedTabs: string[];
  setTab: (next: string) => void;
}) {
  const device = p.selected;
  return (
    <>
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
      {device.role === RadioRoles.cpe && <div ref={setLinkHost} />}
      <EquipmentQueryFailure state={p} tab={tab} isRadio={isRadio} />
      <TabNavContext.Provider
        value={(_, tabTitle) => ({
          title: `${device.name} › ${tabTitle}`,
          route: deviceRoute(device.id, tabTitle),
          label: `${device.name} · ${tabTitle}`,
          aiScope: device.name,
        })}
      >
        <Tabs
          label="Ficha do equipamento"
          items={allowedTabs.map((t) => [t, t])}
          value={tab}
          onChange={setTab}
        />
      </TabNavContext.Provider>
    </>
  );
}

export function EquipmentDetailPane(p: Props) {
  const sessionRoute = useContext(SessionRoute);
  const { detailSurfaceRef } = p;
  const device = p.selected;
  const role = device.role || 'other';
  const allowedTabs = TABS[role] ?? TABS.other;
  const { tab, subTab, setTab, setSubTab, pppTab } = useSheetTabState(
    p,
    sessionRoute,
    allowedTabs,
  );
  const radioRefreshDecision = useRef<RefreshOpening | undefined>(undefined);
  const [radioActions, setRadioActions] = useState<HTMLDivElement | null>(null);
  const [chainHost, setChainHost] = useState<HTMLDivElement | null>(null);
  const [linkHost, setLinkHost] = useState<HTMLDivElement | null>(null);
  const [headerReading, setHeaderReading] = useState<RadioReading>();
  const isRadio = [RadioRoles.ap, RadioRoles.cpe, RadioRoles.ptp].some(
    (r) => r === role,
  );
  useSummaryRefresh(p, tab, isRadio || Boolean(driverOwners[role]));
  const back = createEquipmentBack(p);
  useLayoutEffect(() => {
    p.onBackReady?.(back);
    return () => p.onBackReady?.();
  });
  const hideHeader =
    Boolean(sessionRoute?.active) && !sessionRoute?.target?.inSheet;
  return (
    <EquipmentConfigProvider p={p} open={() => setTab('Configuração')}>
      <section
        ref={detailSurfaceRef}
        tabIndex={-1}
        className="equipment-sheet"
        aria-label="Ficha do equipamento"
      >
        <div hidden={hideHeader}>
          <SheetHeaderBlock
            p={p}
            headerReading={headerReading}
            tab={tab}
            isRadio={isRadio}
            back={back}
            setRadioActions={setRadioActions}
            setChainHost={setChainHost}
            setLinkHost={setLinkHost}
            allowedTabs={allowedTabs}
            setTab={(next) => setTab(next)}
          />
        </div>
        <HeaderActionHost value={radioActions}>
          {(showsRadio(isRadio, tab, role) ||
            role === RadioRoles.cpe ||
            role === RadioRoles.ap) && (
            <RadioEquipment
              key={`${p.profile}|${p.activation}|${device.id}|${device.revision}`}
              profile={p.profile}
              activation={p.activation}
              device={device}
              blocked={p.locked || !p.vault || !device.active}
              refreshAvailable={p.connected && p.vault && !p.locked}
              refreshDecision={radioRefreshDecision}
              tab={tab}
              subTab={subTab}
              onSubTab={setSubTab}
              actionHost={radioActions}
              chainHost={chainHost}
              chainOnly={
                role === RadioRoles.ap && !showsRadio(isRadio, tab, role)
              }
              linkHost={linkHost}
              onReading={role === RadioRoles.cpe ? setHeaderReading : undefined}
              devices={p.devices}
              onAccess={() => setTab('Acesso')}
              openEquipment={p.openById}
              openSession={p.openSession}
            />
          )}
          <EquipmentSheetContent
            p={p}
            tab={tab}
            subTab={subTab}
            pppTab={pppTab}
            retained={role === 'concentrator'}
            shown={showsSheet(isRadio, tab, role)}
            setTab={setTab}
            setSubTab={setSubTab}
          />
        </HeaderActionHost>
      </section>
    </EquipmentConfigProvider>
  );
}

function EquipmentSheetContent({
  p,
  tab,
  subTab,
  pppTab,
  retained,
  shown,
  setTab,
  setSubTab,
}: {
  p: Props;
  tab: string;
  subTab: string;
  pppTab: PPPoETab;
  retained: boolean;
  shown: boolean;
  setTab: (tab: string, sub?: string) => void;
  setSubTab: (tab: string) => void;
}) {
  const render = (panel: string, active: boolean) => (
    <SheetContent
      p={p}
      tab={panel}
      subTab={active ? subTab : ''}
      pppTab={active ? pppTab : 'sessions'}
      onTab={setTab}
      onSubTab={setSubTab}
      onPPP={(sub) => setTab('PPP', sub)}
    />
  );
  if (retained)
    return (
      <RetainedPanels
        current={shown ? tab : undefined}
        limit={6}
        render={render}
      />
    );
  return shown ? render(tab, true) : null;
}

function createEquipmentBack(p: Props) {
  const { surfaceRef, detailReadRef, detailSurfaceRef, selected: device } = p;
  return () => {
    if (p.onCloseDetail) return p.onCloseDetail();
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

function apSystemTab(role: string, tab: string) {
  return role === RadioRoles.ap && (tab === 'IP' || tab === 'Sistema');
}

function showsRadio(isRadio: boolean, tab: string, role: string) {
  return (
    isRadio &&
    tab !== 'Configuração' &&
    tab !== 'Log' &&
    !apSystemTab(role, tab)
  );
}
function showsSheet(isRadio: boolean, tab: string, role: string) {
  return (
    !isRadio ||
    apSystemTab(role, tab) ||
    tab === 'Acesso' ||
    tab === 'Roteador' ||
    tab === 'Configuração' ||
    tab === 'Log'
  );
}
