import { useState } from 'react';
import { useDiagnostic } from './pppoe-diag-state';
import type { Device } from '../equipment/equipment-api';
import { PingResultDetails } from './pppoe-ping-result';
import { Button } from '../../shared/ui/Button';

function StoredPingBody({ view }: { view: ReturnType<typeof useDiagnostic> }) {
  const result = view.rows[0]?.ping;
  if (view.loading)
    return <p role="status">Carregando última sondagem armazenada…</p>;
  if (view.error) return <p role="alert">{view.error}</p>;
  if (result && view.meta)
    return (
      <PingResultDetails
        result={result}
        metaDate={view.meta.provenance.ended_at}
      />
    );
  if (!view.meta) return <p>Nenhuma sondagem armazenada para esta sessão.</p>;
  return null;
}

export function StoredSessionPing(p: {
  profile: string;
  activation: string;
  device: Device;
  observation: string;
  row: string;
  onlyWhenStored?: boolean;
}) {
  const [opened, setOpened] = useState(false);
  const view = useDiagnostic(p.profile, p.activation, p.device, 'ping', {
    observation: p.observation,
    row: p.row,
  });
  const hasStored = Boolean(view.meta || view.rows[0]?.ping);
  if (p.onlyWhenStored && !hasStored && !opened) return null;
  return (
    <>
      <Button
        onClick={() => {
          setOpened(true);
          view.reopen();
        }}
      >
        Reabrir sondagem armazenada
      </Button>
      {opened && <StoredPingBody view={view} />}
    </>
  );
}
