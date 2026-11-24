import type { Device } from '../equipment/equipment-api';
import type { LinkedSessionTarget } from './linked-session-navigation';
import { PPPoESessionDetail } from './pppoe-session-screen';
import { usePPPoEState } from './pppoe-state';
import { PPPoEWorkspace } from './pppoe-workspace';
import { SessionLoading } from './pppoe-session-loading';
import { usePPPoERefs } from './use-pppoe-refs';
import { usePPPoESessionNavigation } from './use-pppoe-session-navigation';
export type PPPoEProps = {
  profile: string;
  activation: string;
  device: Device;
  back: () => void;
  initialTab?: import('./pppoe-state').PPPoETab;
  section?: 'sessions' | 'services';
  refreshAvailable?: boolean;
  sessionTarget?: LinkedSessionTarget;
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

export function PPPoE(p: PPPoEProps) {
  const { profile, activation, device, openEquipment } = p;
  const section = p.section || 'sessions';
  const refs = usePPPoERefs(),
    { detailHeadingRef, detailTriggerRef, detailIntentRef } = refs;
  const s = usePPPoEState(
    profile,
    activation,
    device,
    refs,
    p.initialTab || (section === 'services' ? 'catalog' : 'sessions'),
  );
  const {
    navigation,
    active,
    view,
    waitingForObservation,
    openSession,
    rememberFocus,
  } = usePPPoESessionNavigation(s, refs, p);
  const disabled = s.busy || Boolean(s.job);
  if (active && !view) {
    return (
      <SessionLoading
        tab={s.detailTab}
        onTab={s.setDetailTab}
        login={navigation?.target?.login}
        device={device.name}
        error={sessionOpeningError(s, waitingForObservation)}
        back={navigation.back}
      />
    );
  }
  if (active && view) {
    return (
      <PPPoESessionDetail
        {...s}
        selected={view.selected}
        current={view.current}
        reconnectNotice={view.notice}
        disabled={
          disabled || view.current.observation_id !== s.current?.observation_id
        }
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
      section={section}
      openEquipment={openEquipment}
      onOpenSession={openSession}
      onFocusOrigin={rememberFocus}
    />
  );
}
