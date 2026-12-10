import { useRef, useState } from 'react';
import { useScreenRead } from '../../shared/hooks/use-screen-read';
import {
  radioAPI,
  type InterfaceAPs,
  type RadioResult,
} from '../equipment/radio-api';
import { RadioRoles } from '../equipment/radio-contract';
import type { RadioEquipmentProps } from './radio-equipment-props';

const LINK_CADENCE = 10_000;

export function useAPInterfaceBindings(
  { profile, activation, device }: RadioEquipmentProps,
  doc?: Document,
) {
  const scope = JSON.stringify([profile, activation, device.id]);
  const generation = useRef(0);
  const [result, setResult] = useState<{ scope: string; view: RadioResult }>();
  const status = useScreenRead({
    doc,
    scope,
    enabled: device.role === RadioRoles.ap,
    cadence: LINK_CADENCE,
    read: async (current) => {
      const before = generation.current;
      try {
        const view = await radioAPI.interfaceAPs(profile, activation);
        if (current() && before === generation.current && sameScope(view))
          setResult({ scope, view });
      } catch {
        if (current() && before === generation.current)
          setResult({
            scope,
            view: {
              code: 'SERVICE_UNAVAILABLE',
              profile_id: profile,
              activation_id: activation,
            },
          });
      }
    },
  });
  function sameScope(view: RadioResult) {
    return view.profile_id === profile && view.activation_id === activation;
  }
  function refresh() {
    generation.current++;
    status.retry();
  }
  function saved(view: RadioResult) {
    if (!sameScope(view) || view.code !== 'OK') return;
    setResult({ scope, view });
    refresh();
  }
  const view = result?.scope === scope ? result.view : undefined;
  return { view, status, saved, refresh };
}

export function bindingsForAP(bindings: InterfaceAPs[], ap: string) {
  return bindings.filter((row) => row.ap_ids.includes(ap));
}
