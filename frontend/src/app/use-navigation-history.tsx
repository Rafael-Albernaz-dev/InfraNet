import {
  useCallback,
  useEffect,
  useLayoutEffect,
  useRef,
  useState,
} from 'react';
import { createNavigationHistory, sameStep } from './navigation-history';
import type { NavigationStep } from './navigation-history';

type NavigationState = {
  root: HTMLElement | null;
  scope: string;
  authenticated: boolean;
  step: NavigationStep;
  blocked: boolean;
  restore: (step: NavigationStep) => void;
  attempt?: (action: () => void) => void;
};

function editable(target: EventTarget | null): boolean {
  return (
    target instanceof Element &&
    !!target.closest(
      'input, textarea, select, [contenteditable]:not([contenteditable="false"])',
    )
  );
}

function useHistoryKeyboardAndMouse(
  root: HTMLElement | null,
  back: () => void,
  forward: () => void,
) {
  useEffect(() => {
    const target = root?.ownerDocument;
    if (!target) return;
    const onKey = (event: KeyboardEvent) => {
      if (event.defaultPrevented || event.isComposing) return;
      const isBack =
        event.key === 'Backspace' &&
        !editable(event.target) &&
        !editable(target.activeElement);
      const alt = event.altKey && !event.ctrlKey && !event.metaKey;
      const isAltLeft = alt && event.key === 'ArrowLeft';
      const isAltRight = alt && event.key === 'ArrowRight';
      if (!isBack && !isAltLeft && !isAltRight) return;
      event.preventDefault();
      if (event.repeat) return;
      if (isAltRight) forward();
      else back();
    };
    const onMouseDown = (event: MouseEvent) => {
      if (event.button !== 3 && event.button !== 4) return;
      event.preventDefault();
      if (event.button === 3) back();
      else forward();
    };
    const onMouseUp = (event: MouseEvent) => {
      if (event.button !== 3 && event.button !== 4) return;
      event.preventDefault();
    };
    target.addEventListener('keydown', onKey);
    target.addEventListener('mousedown', onMouseDown, true);
    target.addEventListener('mouseup', onMouseUp);
    return () => {
      target.removeEventListener('keydown', onKey);
      target.removeEventListener('mousedown', onMouseDown, true);
      target.removeEventListener('mouseup', onMouseUp);
    };
  }, [root, back, forward]);
}

export function useNavigationHistory(state: NavigationState) {
  const history = useRef(createNavigationHistory());
  const scope = useRef('');
  const pending = useRef<
    { target: NavigationStep; origin: NavigationStep } | undefined
  >(undefined);
  const current = useRef(state);
  const [availability, setAvailability] = useState({
    canBack: false,
    canForward: false,
  });

  const syncAvailability = useCallback(() => {
    const nextBack = history.current.canBack();
    const nextForward = history.current.canForward();
    setAvailability((prev) =>
      prev.canBack === nextBack && prev.canForward === nextForward
        ? prev
        : { canBack: nextBack, canForward: nextForward },
    );
  }, []);

  const {
    authenticated,
    scope: nextScope,
    step: { route, device, tab, subTab, session },
  } = state;

  useLayoutEffect(() => {
    current.current = state;
  });

  useLayoutEffect(() => {
    const step: NavigationStep = { route, device, tab, subTab, session };
    if (!authenticated || scope.current !== nextScope) {
      scope.current = authenticated ? nextScope : '';
      pending.current = undefined;
      history.current.reset(
        authenticated && route !== 'companies' ? step : undefined,
      );
      syncAvailability();
      return;
    }
    if (pending.current) {
      const { target, origin } = pending.current;
      if (sameStep(target, step)) {
        pending.current = undefined;
        syncAvailability();
        return;
      }
      if (target.device && target.route === step.route && !step.device) return;
      pending.current = undefined;
      history.current.record(origin);
    }
    history.current.record(step);
    syncAvailability();
  }, [
    nextScope,
    authenticated,
    route,
    device,
    tab,
    subTab,
    session,
    syncAvailability,
  ]);

  const move = useCallback(
    (direction: 'back' | 'forward') => {
      const s = current.current;
      if (
        !s.authenticated ||
        s.blocked ||
        s.root?.querySelector('[role="dialog"]')
      )
        return;
      const run = () => {
        const target =
          direction === 'back'
            ? history.current.back()
            : history.current.forward();
        if (!target) return;
        pending.current = { target, origin: s.step };
        syncAvailability();
        s.restore(target);
      };
      if (s.attempt) s.attempt(run);
      else run();
    },
    [syncAvailability],
  );

  const back = useCallback(() => move('back'), [move]);
  const forward = useCallback(() => move('forward'), [move]);

  useHistoryKeyboardAndMouse(state.root, back, forward);

  return {
    back,
    forward,
    canBack: availability.canBack,
    canForward: availability.canForward,
  };
}
