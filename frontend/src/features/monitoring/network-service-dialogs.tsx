import { useState, type FormEvent } from 'react';
import {
  collectorAPI,
  type NetworkServiceStatus,
} from '../../platform/wails/collector';
import { Button } from '../../shared/ui/Button';
import { Dialog } from '../../shared/ui/Dialog';
import {
  mapNetworkServiceError,
  validateNetworkServiceEndpoint,
} from './network-service-model';

export function NetworkServiceLinkDialog(p: {
  initialEndpoint?: string;
  initialError?: string;
  onClose: () => void;
  onLinked: (status: NetworkServiceStatus) => void;
  onLinking: () => void;
}) {
  const [endpoint, setEndpoint] = useState(p.initialEndpoint || '');
  const [invite, setInvite] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState(p.initialError || '');

  const submit = async (e: FormEvent) => {
    e.preventDefault();
    const check = validateNetworkServiceEndpoint(endpoint);
    if (!check.valid) {
      setError(check.message || 'Endereço inválido.');
      return;
    }
    const token = invite.trim();
    setInvite('');
    if (!token) {
      setError('Cole o convite gerado no Serviço de Rede.');
      return;
    }
    setBusy(true);
    setError('');
    try {
      const res = await collectorAPI.networkServiceLink(endpoint.trim(), token);
      if (res.code === 'OK' && res.status) {
        p.onLinked(res.status);
        return;
      }
      if (res.code === 'DEADLINE_EXCEEDED' || res.code === 'DEADLINE') {
        p.onLinking();
        return;
      }
      setError(mapNetworkServiceError(res.code));
    } catch {
      setError(mapNetworkServiceError('SERVICE_UNAVAILABLE'));
    } finally {
      setBusy(false);
    }
  };

  return (
    <Dialog
      title="Vincular ao Serviço de Rede"
      close={p.onClose}
      showClose={false}
    >
      <form onSubmit={(e) => void submit(e)}>
        <p className="muted">
          No Serviço de Rede, em <b>Coletor</b>, gere um convite para esta
          empresa. Ele vale uma vez, por 24 h.
        </p>
        <label className="campo">
          Endereço do Serviço de Rede
          <input
            type="text"
            value={endpoint}
            onChange={(e) => setEndpoint(e.target.value)}
            autoComplete="off"
          />
        </label>
        <label className="campo">
          Convite
          <input
            type="password"
            value={invite}
            onChange={(e) => setInvite(e.target.value)}
            autoComplete="off"
          />
        </label>
        {error && (
          <p className="st-off" role="alert">
            {error}
          </p>
        )}
        <p className="muted">
          Fora deste computador, o endereço precisa começar com https://. O
          coletor cria uma chave própria desta empresa, que nunca sai do cofre
          dele.
        </p>
        <div className="foot">
          <Button type="button" onClick={p.onClose} disabled={busy}>
            Cancelar
          </Button>
          <Button type="submit" kind="primary" disabled={busy}>
            Vincular
          </Button>
        </div>
      </form>
    </Dialog>
  );
}

export function NetworkServiceUnlinkDialog(p: {
  onClose: () => void;
  onUnlinked: () => void;
}) {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');

  const confirm = async () => {
    setBusy(true);
    setError('');
    try {
      const res = await collectorAPI.networkServiceUnlink();
      if (res.code === 'OK') {
        p.onUnlinked();
        return;
      }
      setError('Não foi possível desvincular agora. Tente de novo.');
    } catch {
      setError('Não foi possível desvincular agora. Tente de novo.');
    } finally {
      setBusy(false);
    }
  };

  return (
    <Dialog
      title="Desvincular do Serviço de Rede?"
      close={p.onClose}
      showClose={false}
    >
      <p>
        O coletor para de enviar e apaga a chave desta empresa. O que já chegou
        ao Serviço de Rede continua lá até sair do histórico dele (7 dias). Para
        voltar, gere um convite novo.
      </p>
      {error && (
        <p className="st-off" role="alert">
          {error}
        </p>
      )}
      <div className="foot">
        <Button type="button" onClick={p.onClose} disabled={busy}>
          Cancelar
        </Button>
        <Button
          type="button"
          kind="primary"
          disabled={busy}
          onClick={() => void confirm()}
        >
          Desvincular
        </Button>
      </div>
    </Dialog>
  );
}
