import { useState } from 'react';
import { radioAPI, equipmentAPI } from '../../platform/wails/presentation';
import { DeviceLink } from '../../shared/ui/ResourceLink';
import { useScreenRead } from '../../shared/hooks/use-screen-read';
import { useOwnerDocument } from '../../shared/hooks/use-owner-document';
import { isTransientRead, readMatchesScope } from '../../shared/read-retry';
import { ScreenReadStatus } from '../../shared/ui/ScreenReadStatus';
type Props = {
  profile: string;
  activation: string;
  deviceId: string;
  observation: string;
  row: string;
  open?: (id: string) => void;
};

export function SessionCPE(p: Props) {
  const [doc, attach] = useOwnerDocument();
  return (
    <span ref={attach}>
      <SessionCPERead {...p} doc={doc} />
    </span>
  );
}

function SessionCPERead(p: Props & { doc?: Document }) {
  const key = [p.profile, p.activation, p.deviceId, p.observation, p.row].join(
    '|',
  );
  const [state, setState] = useState<{
    key: string;
    id?: string;
    name?: string;
    failed?: boolean;
  }>();
  const status = useScreenRead({
    doc: p.doc,
    enabled: Boolean(p.observation && p.row),
    scope: key,
    cadence: 0,
    retryAfterTimeout: true,
    read: async (current) => {
      try {
        const r = await radioAPI.link(
          p.profile,
          p.activation,
          p.deviceId,
          p.observation,
          p.row,
        );
        if (!current()) return;
        if (isTransientRead(r.code)) return 'retry';
        if (!readMatchesScope(r, p.profile, p.activation))
          throw Error('link unavailable');
        const id = r.data?.link?.cpe_id;
        if (!id) {
          setState({ key });
          return;
        }
        const d = await equipmentAPI.get(p.profile, p.activation, id);
        if (!current()) return;
        if (isTransientRead(d.code)) return 'retry';
        if (
          !readMatchesScope(d, p.profile, p.activation) ||
          d.data?.device?.id !== id
        )
          throw Error('device unavailable');
        setState({ key, id, name: d.data.device.name });
      } catch {
        if (current()) setState({ key, failed: true });
      }
    },
  });
  if (state?.key !== key && status.elapsed >= 3)
    return <ScreenReadStatus status={status} operation="CPE da sessão" />;
  if (state?.key !== key) return <span className="muted">Lendo vínculo…</span>;
  if (state.failed) return <span>Não informado nesta leitura</span>;
  return state.id ? (
    <DeviceLink
      className="row-trigger"
      id={state.id}
      name={state.name || state.id}
      onOpen={p.open}
    />
  ) : (
    <>Sem vínculo</>
  );
}
