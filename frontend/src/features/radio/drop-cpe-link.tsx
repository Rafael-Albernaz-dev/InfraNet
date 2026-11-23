import { useContext, useState } from 'react';
import { Button } from '../../shared/ui/Button';
import { Dialog } from '../../shared/ui/Dialog';
import { radioAPI, type RadioLink } from '../equipment/radio-api';
import { radioMessage } from './radio-messages';
import { APClientRoute } from './ap-client-route';

export function DropCPELink({
  target,
  link,
  operation,
  close,
}: {
  target: {
    profile: string;
    activation: string;
    revision: number;
    openEquipment?: (id: string) => void;
    onDropped: () => void;
  };
  link: RadioLink;
  operation: string;
  close: () => void;
}) {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const openClient = useContext(APClientRoute);
  const { profile, activation } = target;
  async function drop(deactivate: boolean) {
    setBusy(true);
    setError('');
    try {
      const result = await radioAPI.dropLink(profile, activation, {
        deactivate,
        scope: link.scope,
        operation_id: operation,
        revision: target.revision,
        pair: {
          concentrator_id: link.concentrator_id,
          login: link.login || link.mac,
          cpe_id: link.cpe_id,
        },
      });
      if (result.code !== 'OK') {
        setError(radioMessage(result.code));
        return;
      }
      close();
      if (openClient) {
        openClient({
          ap: link.ap_id,
          mac: link.mac,
          interface: link.interface,
        });
      } else target.openEquipment?.(link.ap_id);
      target.onDropped();
    } catch {
      setError('Não foi possível confirmar a alteração. Tente novamente.');
    } finally {
      setBusy(false);
    }
  }
  return (
    <Dialog
      title="Desvincular CPE"
      close={() => {
        if (!busy) close();
      }}
      portal
    >
      <p>
        A CPE mantém o último IP no inventário. O Enlace deixa de refazer este
        par automaticamente.
      </p>
      {error && <p role="alert">{error}</p>}
      <Button kind="primary" disabled={busy} onClick={() => void drop(false)}>
        Manter no inventário, sem login
      </Button>
      <Button disabled={busy} onClick={() => void drop(true)}>
        Desativar a CPE
      </Button>
    </Dialog>
  );
}
