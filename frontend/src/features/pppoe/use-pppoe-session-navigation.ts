import { pppoeAPI, type PPRow } from '../../platform/wails/presentation';
import type { PPObservation } from '../../platform/wails/pppoe-types';
import {
  useContext,
  useEffect,
  useLayoutEffect,
  useRef,
  useState,
} from 'react';
import { useOpenLinkedSession } from './linked-session-navigation';
import type { PPPoEProps } from './pppoe';
import type { PPPoERefs, usePPPoEState } from './pppoe-state';

import type {
  EnlaceEntry,
  SessionNavigation,
  SessionRouteTarget,
} from '../equipment/session-navigation';
import { SessionRoute } from '../equipment/session-navigation';
import { sessionReconnectNotice } from './session-by-login';
type State = ReturnType<typeof usePPPoEState>;
function useSessionReturnFocus(
  select: State['select'],
  searchControlRef: PPPoERefs['searchControlRef'],
  active: boolean,
) {
  const wasActive = useRef(false);
  const returnFocus = useRef<{ container: Element; label: string } | undefined>(
    undefined,
  );
  useEffect(() => {
    if (wasActive.current && !active) {
      select(undefined);
      const origin = returnFocus.current;
      queueMicrotask(() => {
        const focused = origin?.container.ownerDocument.activeElement;
        if (
          focused &&
          focused !== origin?.container.ownerDocument.body &&
          focused.isConnected &&
          origin?.container.contains(focused)
        )
          return;
        const button = Array.from(
          origin?.container.querySelectorAll('button') || [],
        ).find(
          (element) => element.getAttribute('aria-label') === origin?.label,
        );
        if (button) button.focus();
        else searchControlRef.current?.focus();
      });
    }
    wasActive.current = active;
  }, [active, select, searchControlRef]);
  const rememberFocus = (element: HTMLElement) => {
    const container = element.closest('.pppoe-workspace')?.parentElement;
    const label = element.getAttribute('aria-label');
    if (container && label) returnFocus.current = { container, label };
  };
  return rememberFocus;
}
function matchesTarget(
  target: SessionRouteTarget | undefined,
  s: State,
  deviceID: string,
) {
  if (!target) return true;
  return (
    target.device === deviceID &&
    target.observation === s.current?.observation_id &&
    target.row === s.selected?.row_id &&
    target.login === s.selected?.login
  );
}
function linkedTarget(
  n: SessionNavigation | undefined,
  matches: boolean,
  fallback: PPPoEProps['sessionTarget'],
): PPPoEProps['sessionTarget'] {
  if (n?.target && !matches)
    return {
      deviceID: n.target.device,
      observation: n.target.observation,
      row: n.target.row,
      login: n.target.login,
    };
  if (!n?.active) return fallback;
  return undefined;
}

type SessionView = {
  key: string;
  current: PPObservation;
  selected: PPRow;
  notice?: string;
};

function selectSessionTarget(
  s: State,
  navigation: SessionNavigation,
  snapshot: SessionView | undefined,
  display: SessionView | undefined,
  fallback: PPPoEProps['sessionTarget'],
) {
  const current = s.current?.observation_id;
  const matches = matchesTarget(navigation.target, s, s.device.id);
  const waitingForObservation = Boolean(
    snapshot &&
    !display &&
    navigation.target &&
    snapshot.current.observation_id === current &&
    navigation.target.observation !== current,
  );
  const loaded = Boolean(display && display.current.observation_id === current);
  return {
    matches,
    waitingForObservation,
    target: waitingForObservation
      ? undefined
      : linkedTarget(navigation, loaded || matches, fallback),
  };
}

function acceptedRow(
  row: PPRow,
  target: PPPoEProps['sessionTarget'],
  refreshed: boolean,
) {
  if (!target) return false;
  if (target.login && row.login !== target.login) return false;
  return refreshed || row.row_id === target.row;
}

function useSessionSnapshot(
  s: State,
  navigation: SessionNavigation,
  fallback: PPPoEProps['sessionTarget'],
  onConsumed: PPPoEProps['onSessionConsumed'],
  openSession: (row: PPRow, origin?: string, entry?: EnlaceEntry) => void,
) {
  const [snapshot, setSnapshot] = useState<SessionView>();
  const key = sessionViewKey(s.context, navigation.target);
  const display = snapshot?.key === key ? snapshot : undefined;
  const { matches, waitingForObservation, target } = selectSessionTarget(
    s,
    navigation,
    snapshot,
    display,
    fallback,
  );
  useOpenLinkedSession(s, target, (row, refreshed) => {
    if (!acceptedRow(row, target, refreshed)) {
      s.setError('A sessão retornada não corresponde ao alvo solicitado.');
      return;
    }
    if (navigation.active && navigation.target) {
      if (!s.current) return;
      s.select(row);
      setSnapshot({
        key,
        current: s.current,
        selected: row,
        notice:
          sessionReconnectNotice(
            display?.selected,
            row,
            s.current.provenance.ended_at,
          ) || display?.notice,
      });
      return;
    }
    if (s.current) {
      const opened = {
        device: s.device.id,
        login: row.login,
        observation: s.current.observation_id,
        row: row.row_id,
      };
      setSnapshot({
        key: sessionViewKey(s.context, opened),
        current: s.current,
        selected: row,
      });
    }
    s.select(row);
    onConsumed?.();
    openSession(row, target?.originDevice, target?.enlaceEntry);
  });
  const view =
    display ||
    (matches && s.selected && s.current
      ? { key, current: s.current, selected: s.selected }
      : undefined);
  return { view, waitingForObservation };
}

function sessionViewKey(context: string, target?: SessionRouteTarget) {
  return target
    ? [
        context,
        target.device,
        target.login,
        target.observation,
        target.row,
      ].join('|')
    : '';
}

function useOpenSessionRefresh(
  s: State,
  active: boolean,
  heading: PPPoERefs['detailHeadingRef'],
) {
  const { profile, activation, device, setCurrent } = s;
  useEffect(() => {
    if (!active) return;
    let alive = true;
    let pending = false;
    const timer = setInterval(() => {
      if (
        pending ||
        heading.current?.ownerDocument.visibilityState === 'hidden'
      )
        return;
      pending = true;
      void pppoeAPI
        .current(profile, activation, device.id)
        .then((result) => {
          if (
            !alive ||
            result.code !== 'OK' ||
            result.profile_id !== profile ||
            result.activation_id !== activation
          )
            return;
          const next = result.data?.current;
          if (next)
            setCurrent((old) =>
              old?.observation_id === next.observation_id ? old : next,
            );
        })
        .catch(() => {
          // Keep displaying the last accepted session during a local service interruption.
        })
        .finally(() => {
          pending = false;
        });
    }, 5000);
    return () => {
      alive = false;
      clearInterval(timer);
    };
  }, [profile, activation, device.id, setCurrent, active, heading]);
}
function useSessionNavigation(): SessionNavigation {
  const external = useContext(SessionRoute);
  const [target, setTarget] = useState<SessionRouteTarget>();
  return (
    external || {
      active: !!target,
      target,
      open: setTarget,
      back: () => setTarget(undefined),
      leave: () => setTarget(undefined),
    }
  );
}
export function usePPPoESessionNavigation(
  s: State,
  refs: PPPoERefs,
  p: PPPoEProps,
) {
  const navigation = useSessionNavigation(),
    { device, sessionTarget, onSessionConsumed } = p;
  const active = navigation.active;
  const { detailIntentRef } = refs;
  useLayoutEffect(() => {
    if (!active) ++detailIntentRef.current;
  }, [active, detailIntentRef]);
  const rememberFocus = useSessionReturnFocus(
    s.select,
    refs.searchControlRef,
    active,
  );
  const openSession = (
    row: PPRow,
    originDevice?: string,
    enlaceEntry?: EnlaceEntry,
  ) => {
    if (!s.current) return;
    navigation?.open({
      device: device.id,
      observation: s.current.observation_id,
      row: row.row_id,
      login: row.login,
      ...(originDevice ? { originDevice } : {}),
      ...(enlaceEntry ? { enlaceEntry } : {}),
    });
  };
  const session = useSessionSnapshot(
    s,
    navigation,
    sessionTarget,
    onSessionConsumed,
    openSession,
  );
  useOpenSessionRefresh(s, active, refs.detailHeadingRef);
  return { navigation, active, ...session, openSession, rememberFocus };
}
