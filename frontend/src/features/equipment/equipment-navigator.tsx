import { useCallback, useState } from 'react';
import { useScreenRead } from '../../shared/hooks/use-screen-read';
import { isTransientRead, readMatchesScope } from '../../shared/read-retry';
import { pppoeAPI } from '../../platform/wails/presentation';
import type { MutableRefObject } from 'react';
import type { Device } from './equipment-api';
import { equipmentAPI, equipmentMessage } from './equipment-api';
import type { LinkedSessionTarget } from './session-navigation';
export function useEquipmentNavigator(p: {
  doc?: Document;
  profile: string;
  activation: string;
  scopeRef: MutableRefObject<string>;
  surfaceRef: MutableRefObject<number>;
  mountedRef: MutableRefObject<boolean>;
  open: (device: Device, target?: LinkedSessionTarget) => void;
  error: (message: string) => void;
}) {
  const { profile, activation, scopeRef, surfaceRef, mountedRef, open, error } =
    p;
  const [request, setRequest] = useState<{
    scope: string;
    id: string;
    intent: number;
    linked?: LinkedSessionTarget;
  }>();
  const scope = `${profile}|${activation}`;
  const openById = useCallback(
    (id: string, target?: LinkedSessionTarget) => {
      const intent = ++surfaceRef.current;
      // The summary needs the current observation. Start it while the concentrator sheet resolves.
      const linked = target && {
        ...target,
        initialCurrent: pppoeAPI
          .current(profile, activation, id)
          .catch(() => undefined),
      };
      setRequest({ id, intent, linked, scope });
    },
    [profile, activation, surfaceRef, scope],
  );
  const readStatus = useScreenRead({
    doc: p.doc,
    scope: JSON.stringify([scope, request?.intent]),
    enabled: request?.scope === scope,
    cadence: 0,
    retryAfterTimeout: true,
    read: async (current) => {
      if (!request) return;
      const owns = () =>
        current() &&
        mountedRef.current &&
        scopeRef.current === scope &&
        surfaceRef.current === request.intent;
      if (!owns()) return;
      const reply = await equipmentAPI
        .get(profile, activation, request.id)
        .catch(() => undefined);
      if (!owns()) return;
      if (isTransientRead(reply?.code)) return 'retry';
      setRequest(undefined);
      if (
        readMatchesScope(reply, profile, activation) &&
        reply.data?.device?.id === request.id
      )
        open(reply.data.device, request.linked);
      else
        error(
          equipmentMessage(
            reply?.code === 'OK'
              ? 'REVISION_CONFLICT'
              : reply?.code || 'SERVICE_UNAVAILABLE',
          ),
        );
    },
  });
  return {
    openById,
    navigatorRead: readStatus,
    openingDevice: request?.scope === scope,
  };
}
