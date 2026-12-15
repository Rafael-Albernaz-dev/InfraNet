import { useCallback, useRef, useState } from 'react';
import {
  SessionRoute,
  type SessionRouteTarget,
} from '../features/equipment/session-navigation';
import {
  NavigationGuard,
  type NavigationAttempt,
} from '../shared/navigation-guard';
import { Button } from '../shared/ui/Button';
import { Equipment as EquipmentView } from './pages/equipment';
import type { EquipmentProps } from './pages/equipment';

export function Equipment(props: EquipmentProps) {
  const [state, setState] = useState({
    prop: props.addPage,
    adding: Boolean(props.addPage),
  });
  const [hasDetailBack, setHasDetailBack] = useState(false);
  const [returnOrigin, setReturnOrigin] = useState<string>();
  const [sessionTarget, setSessionTarget] = useState<SessionRouteTarget>();
  const backRef = useRef<(() => void) | undefined>(undefined);
  const guardRef = useRef<NavigationAttempt | undefined>(undefined);
  const registerGuard = useCallback((attempt?: NavigationAttempt) => {
    guardRef.current = attempt;
  }, []);
  if (state.prop !== props.addPage)
    setState({ prop: props.addPage, adding: Boolean(props.addPage) });
  const setAdding = (adding: boolean) =>
    setState({ prop: props.addPage, adding });
  const adding = state.adding;
  const canBack = adding || hasDetailBack || Boolean(sessionTarget);
  const runBack = () => {
    const navigateBack = () => {
      if (sessionTarget) {
        setReturnOrigin(sessionTarget.originDevice);
        setSessionTarget(undefined);
        return;
      }
      if (adding) {
        setAdding(false);
        props.onAddBack?.();
        return;
      }
      backRef.current?.();
    };
    if (guardRef.current) guardRef.current(navigateBack);
    else navigateBack();
  };
  return (
    <NavigationGuard.Provider value={registerGuard}>
      <SessionRoute.Provider
        value={{
          active: Boolean(sessionTarget),
          target: sessionTarget,
          returnOrigin,
          consumeReturnOrigin: () => setReturnOrigin(undefined),
          open: (next) => setSessionTarget(next),
          back: () => setSessionTarget(undefined),
          leave: () => setSessionTarget(undefined),
        }}
      >
        {canBack && (
          <Button aria-label="Voltar" onClick={runBack}>
            ←
          </Button>
        )}
        <EquipmentView
          {...props}
          addPage={adding}
          onAdd={() => {
            setAdding(true);
            props.onAdd?.();
          }}
          onAddBack={() => {
            setAdding(false);
            props.onAddBack?.();
          }}
          onBackReady={(fn) => {
            backRef.current = fn;
            setHasDetailBack(Boolean(fn));
            props.onBackReady?.(fn);
          }}
        />
      </SessionRoute.Provider>
    </NavigationGuard.Provider>
  );
}
