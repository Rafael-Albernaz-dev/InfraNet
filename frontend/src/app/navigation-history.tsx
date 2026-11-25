import type { RouteName } from '../features/access/desktop-model';
import type { SessionRouteTarget } from '../features/equipment/session-navigation';

export type NavigationStep = {
  route: RouteName;
  device: string;
  tab?: string;
  subTab?: string;
  session?: SessionRouteTarget;
};

function sameSession(a?: SessionRouteTarget, b?: SessionRouteTarget): boolean {
  return (
    a?.row === b?.row &&
    a?.observation === b?.observation &&
    a?.login === b?.login &&
    Boolean(a?.inSheet) === Boolean(b?.inSheet)
  );
}

export function sameStep(a: NavigationStep, b: NavigationStep): boolean {
  return (
    a.route === b.route &&
    a.device === b.device &&
    (a.tab || '') === (b.tab || '') &&
    (a.subTab || '') === (b.subTab || '') &&
    sameSession(a.session, b.session)
  );
}

export function createNavigationHistory(limit = 50) {
  let steps: NavigationStep[] = [];
  let index = -1;
  return {
    reset(step?: NavigationStep) {
      steps = step ? [step] : [];
      index = step ? 0 : -1;
    },
    record(step: NavigationStep) {
      if (index >= 0 && sameStep(steps[index], step)) return;
      steps = steps.slice(0, index + 1);
      const origin = step.session?.originDevice;
      const previous = steps[steps.length - 1];
      const before = steps[steps.length - 2];
      if (
        origin &&
        previous?.route === 'equipment' &&
        previous.device === step.session?.device &&
        before?.route === 'equipment' &&
        before.device === origin
      ) {
        steps.pop();
      }
      steps.push(step);
      if (steps.length > limit) steps.shift();
      index = steps.length - 1;
    },
    back(): NavigationStep | undefined {
      if (index <= 0) return undefined;
      index -= 1;
      return steps[index];
    },
    forward(): NavigationStep | undefined {
      if (index < 0 || index >= steps.length - 1) return undefined;
      index += 1;
      return steps[index];
    },
    canBack(): boolean {
      return index > 0;
    },
    canForward(): boolean {
      return index >= 0 && index < steps.length - 1;
    },
  };
}
