import { useContext, useEffect, useState } from 'react';
import type { Device } from '../equipment/equipment-api';
import { SessionRoute } from '../equipment/session-navigation';
import type { LinkedSessionTarget } from './linked-session-navigation';
import { PPPoESessionDetail } from './pppoe-session-screen';
import { usePPPoEState, type PPPoETab } from './pppoe-state';
import { PPPoEWorkspace } from './pppoe-workspace';
import { SessionLoading } from './pppoe-session-loading';
import { usePPPoERefs } from './use-pppoe-refs';
import { usePPPoESessionNavigation } from './use-pppoe-session-navigation';
export type PPPoEProps = {
  profile: string;
  activation: string;
  device: Device;
  back: () => void;
  initialTab?: PPPoETab;
  controlledTab?: PPPoETab;
  onTabChange?: (tab: PPPoETab) => void;
  controlledDetailTab?: 'traffic' | 'information' | 'link' | 'history';
  onDetailTabChange?: (
    tab: 'traffic' | 'information' | 'link' | 'history',
  ) => void;
  section?: 'sessions' | 'services';
  readBlockReason?: string;
  sessionTarget?: LinkedSessionTarget;
  initialCurrent?: LinkedSessionTarget['initialCurrent'];
  onSessionConsumed?: () => void;
  openEquipment?: (id: string) => void;
};
function sessionOpeningError(
  s: ReturnType<typeof usePPPoEState>,
  waitingForObservation: boolean,
) {
  if (s.error) return s.error;
  if (waitingForObservation)
    return 'A observação solicitada ainda não está disponível.';
  if (!s.loading && !s.current) return 'Nenhuma leitura de sessões disponível.';
}

function initialPPPoETab(
  p: PPPoEProps,
  section: 'sessions' | 'services',
): PPPoETab {
  if (p.controlledTab) return p.controlledTab;
  if (p.initialTab) return p.initialTab;
  return section === 'services' ? 'catalog' : 'sessions';
}

export function PPPoE(p: PPPoEProps) {
  const [node, setNode] = useState<HTMLDivElement | null>(null);
  return (
    <div ref={setNode}>
      <PPPoEContent
        {...p}
        doc={node?.ownerDocument}
        initialCurrent={p.initialCurrent ?? p.sessionTarget?.initialCurrent}
      />
    </div>
  );
}

function PPPoEContent(p: PPPoEProps & { doc?: Document }) {
  const { profile, activation, device, openEquipment } = p;
  const listVisible = !useContext(SessionRoute)?.active;
  const section = p.section || 'sessions';
  const refs = usePPPoERefs(),
    { detailHeadingRef, detailTriggerRef, detailIntentRef } = refs;
  const s = usePPPoEState(profile, activation, device, refs, {
    initialTab: initialPPPoETab(p, section),
    doc: p.doc,
    initialCurrent: p.initialCurrent,
    listVisible,
  });
  useEffect(() => {
    if (p.controlledTab && p.controlledTab !== s.tab) {
      s.setTab(p.controlledTab);
    }
  }, [p.controlledTab, s]);
  const {
    navigation,
    active,
    view,
    waitingForObservation,
    detailRead,
    openSession,
    rememberFocus,
  } = usePPPoESessionNavigation(s, refs, p);
  const disabled = s.busy || Boolean(s.job);
  const detailTab = p.controlledDetailTab ?? s.detailTab;
  const setDetailTab = (
    next: 'traffic' | 'information' | 'link' | 'history',
  ) => {
    s.setDetailTab(next);
    p.onDetailTabChange?.(next);
  };
  if (active && !view) {
    return (
      <SessionLoading
        tab={detailTab}
        onTab={setDetailTab}
        login={navigation?.target?.login}
        device={device.name}
        error={sessionOpeningError(s, waitingForObservation)}
        readStatus={s.current ? detailRead : s.initialRead}
        back={navigation.back}
      />
    );
  }
  if (active && view) {
    const { inSheet, enlaceEntry } = navigation.target ?? {};
    return (
      <PPPoESessionDetail
        {...s}
        detailTab={detailTab}
        setDetailTab={setDetailTab}
        selected={view.selected}
        current={view.current}
        reconnectNotice={view.notice}
        embedded={Boolean(inSheet)}
        enlaceEntry={enlaceEntry}
        disabled={
          disabled || view.current.observation_id !== s.current?.observation_id
        }
        onObservationReplaced={() => s.bump((n) => n + 1)}
        openEquipment={(id) => {
          navigation?.leave();
          openEquipment?.(id);
        }}
        detailHeadingRef={detailHeadingRef}
        detailTriggerRef={detailTriggerRef}
        detailIntentRef={detailIntentRef}
        back={navigation.back}
      />
    );
  }
  return (
    <PPPoEWorkspace
      s={s}
      refs={refs}
      disabled={disabled}
      readBlockReason={p.readBlockReason}
      section={section}
      embedded={p.controlledTab !== undefined}
      openEquipment={openEquipment}
      onOpenSession={openSession}
      onFocusOrigin={rememberFocus}
      onTabChange={p.onTabChange}
    />
  );
}
