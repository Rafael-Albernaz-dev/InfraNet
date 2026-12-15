import { SessionQualityBlock } from './pppoe-session-quality';
import { SessionPPPLogBlock } from './pppoe-session-log';
import {
  SessionConnections,
  SessionRegistration,
} from './pppoe-session-panels';
import { SessionEventsBlock } from './pppoe-session-events';
import {
  sessionTabs,
  type SessionDetailTab,
} from '../../shared/session-detail-tabs';
import { WorkspaceTitle } from '../../shared/ui/WorkspaceTitle';
import { RadioModes } from '../equipment/radio-contract';
import { usePPReadState, type ReadState } from './pppoe-read-state';
import { ReadPanelBody } from './pppoe-read-panel-body';
import type { PPRow } from '../../platform/wails/presentation';
import type { Device } from '../equipment/equipment-api';
import { formatPPUptime } from '../equipment/pppoe-format';
import { SessionHeader } from './pppoe-session-header';
import {
  SessionCoreBlock,
  SessionPlanBlock,
} from './pppoe-session-summary-blocks';
import type { PPPoESessionDetailProps } from './pppoe-session-props';
import type {
  PPObservation,
  PPReadRow,
} from '../../platform/wails/pppoe-types';
import { SessionLinkPanel } from './session-link-slot';
import { SessionChain } from './session-chain';
import { DataBlock } from '../../shared/ui/DataBlock';
import { Tabs } from '../../shared/ui/Tabs';
import { sessionRoute, TabNavContext } from '../../shared/workspace-context';

type SessionInformationTabProps = {
  selected: PPRow;
  current: PPObservation;
  sample?: PPReadRow;
  profile: string;
  activation: string;
  device: Device;
  disabled: boolean;
  fastTrack?: number;
  openEquipment?: (id: string) => void;
  onTraffic: () => void;
  onLog: () => void;
  onConnections: () => void;
  onLink: () => void;
  onRegistration: () => void;
  beforePing: () => Promise<void>;
  afterPing: () => void;
};
function SessionInformationTab(p: SessionInformationTabProps) {
  const { selected, current, profile, activation, device, disabled } = p;
  const isOffline = selected.state === 'OFFLINE';
  return (
    <>
      <div className="grid chart-grid">
        <SessionCoreBlock
          selected={selected}
          current={current}
          device={device}
          fastTrack={p.fastTrack}
          openEquipment={p.openEquipment}
        />
        <SessionQualityBlock
          {...p}
          observation={current.observation_id}
          overview={{
            sample: p.sample,
            onTraffic: p.onTraffic,
            onConnections: p.onConnections,
          }}
        />
        <SessionPlanBlock
          source={{ profile, activation, device: device.id }}
          selected={selected}
          current={current}
          fastTrack={p.fastTrack}
          onRegistration={p.onRegistration}
        />
        <SessionLinkPanel
          compact
          profile={profile}
          activation={activation}
          device={device}
          observation={current.observation_id}
          row={selected.row_id}
          pppoeUptime={formatPPUptime(selected.uptime)}
          identity={{ login: selected.login, caller_id: selected.caller_id }}
          blocked={disabled || isOffline}
          onOpenEquipment={p.openEquipment}
          onOpenLink={p.onLink}
        />
      </div>
      <div className="sp10" />
      <SessionPPPLogBlock
        profile={profile}
        activation={activation}
        device={device}
        login={selected.login}
        onFullLog={p.onLog}
      />
    </>
  );
}
function SessionDetailNav({
  login,
  deviceId,
  observationId,
  detailTab,
  setDetailTab,
}: {
  login: string;
  deviceId: string;
  observationId: string;
  detailTab: SessionDetailTab;
  setDetailTab: (t: SessionDetailTab) => void;
}) {
  return (
    <TabNavContext.Provider
      value={(_, tabTitle) => ({
        title: `${login} › ${tabTitle}`,
        route: sessionRoute(login, deviceId, observationId, tabTitle),
        label: `${login} · ${tabTitle}`,
        aiScope: login,
      })}
    >
      <Tabs
        label="Detalhes da sessão"
        items={sessionTabs}
        value={detailTab}
        onChange={setDetailTab}
      />
    </TabNavContext.Provider>
  );
}
function SessionTrafficTab(p: PPPoESessionDetailProps & { live: ReadState }) {
  if (p.selected.state === 'OFFLINE')
    return (
      <DataBlock
        title="Tráfego"
        source={`SSH (${p.device.name})`}
        data={{ state: 'ready', content: <p>Sem leitura: sessão OFFLINE</p> }}
      />
    );
  const props = {
    profile: p.profile,
    activation: p.activation,
    device: p.device,
    observation: p.current.observation_id,
    rows: [p.selected.row_id],
    traffic: true,
    panel: true,
    blocked: p.disabled,
  };
  return (
    <DataBlock
      title="Tráfego"
      source={`SSH (${p.device.name})`}
      data={{
        state: 'ready',
        content: <ReadPanelBody s={p.live} props={props} />,
      }}
    />
  );
}
function SessionDetailContent(
  p: PPPoESessionDetailProps & { live: ReadState },
) {
  const {
    selected,
    current,
    profile,
    activation,
    device,
    disabled,
    fastTrack,
    openEquipment,
  } = p;
  if (p.detailTab === 'history')
    return <SessionConnections {...p} beforePing={p.live.cancel} />;
  if (p.detailTab === 'registration') return <SessionRegistration {...p} />;
  if (p.detailTab === 'log')
    return (
      <SessionPPPLogBlock
        profile={profile}
        activation={activation}
        device={device}
        login={selected.login}
      />
    );
  if (p.detailTab === 'events')
    return (
      <SessionEventsBlock
        profile={profile}
        activation={activation}
        device={device}
        login={selected.login}
      />
    );
  if (p.detailTab === 'traffic') return <SessionTrafficTab {...p} />;
  if (p.detailTab === 'link')
    return (
      <SessionLinkPanel
        enlaceEntry={p.enlaceEntry || 'session'}
        profile={profile}
        activation={activation}
        device={device}
        observation={current.observation_id}
        row={selected.row_id}
        pppoeUptime={formatPPUptime(selected.uptime)}
        identity={{ login: selected.login, caller_id: selected.caller_id }}
        blocked={disabled || selected.state === 'OFFLINE'}
        onOpenEquipment={openEquipment}
      />
    );
  return (
    <SessionInformationTab
      selected={selected}
      current={current}
      sample={lastSessionSample(p.live)}
      profile={profile}
      activation={activation}
      device={device}
      disabled={disabled}
      onTraffic={() => p.setDetailTab('traffic')}
      onLog={() => p.setDetailTab('log')}
      onConnections={() => p.setDetailTab('history')}
      onLink={() => p.setDetailTab('link')}
      onRegistration={() => p.setDetailTab('registration')}
      beforePing={p.live.cancel}
      afterPing={() => {
        if (!disabled && selected.state !== 'OFFLINE')
          void p.live.start(RadioModes.live);
      }}
      fastTrack={fastTrack}
      openEquipment={openEquipment}
    />
  );
}
function lastSessionSample(live: ReadState) {
  if (live.awaitingSample || (live.sampleAge < 6000 && !live.error))
    return live.result?.rows[0];
}

export function PPPoESessionDetail(p: PPPoESessionDetailProps) {
  // Only Traffic uses another read. The other tabs share the live one, so a tab
  // change keeps it open instead of cancelling and asking for it again.
  const read = p.detailTab === 'traffic' ? p.detailTab : RadioModes.live;
  return (
    <SessionDetailLive
      key={JSON.stringify([
        p.profile,
        p.device.id,
        p.selected.login,
        p.selected.caller_id,
        read,
      ])}
      {...p}
    />
  );
}
function SessionDetailLive(p: PPPoESessionDetailProps) {
  const {
    current,
    profile,
    activation,
    device,
    selected,
    openEquipment,
    detailTab,
    setDetailTab,
  } = p;
  const { setRoot, ...live } = usePPReadState({
    profile,
    activation,
    device,
    observation: current.observation_id,
    rows: [selected.row_id],
    traffic: detailTab === 'traffic',
    automaticLive: detailTab !== 'traffic',
    blocked: p.disabled || selected.state === 'OFFLINE',
    onObservationReplaced: p.onObservationReplaced,
  });
  return (
    <section
      ref={setRoot}
      className="session-screen"
      aria-label="Detalhes da sessão"
    >
      <WorkspaceTitle title={selected.login} />
      <SessionHeader
        {...p}
        embedded={p.embedded}
        sample={lastSessionSample(live)}
      />
      {p.reconnectNotice && (
        <p className="note" role="status">
          {p.reconnectNotice}
        </p>
      )}
      <SessionChain
        profile={profile}
        activation={activation}
        device={device}
        observation={current.observation_id}
        row={selected.row_id}
        login={selected.login}
        caller={selected.caller_id}
        open={openEquipment}
      />
      <SessionDetailNav
        login={selected.login}
        deviceId={device.id}
        observationId={current.observation_id}
        detailTab={detailTab}
        setDetailTab={setDetailTab}
      />
      <SessionDetailContent {...p} live={live} />
    </section>
  );
}
