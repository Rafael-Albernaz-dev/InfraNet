import { useCallback, useContext, useEffect, useState } from 'react';
import type { ReactNode } from 'react';
import { equipmentAPI as api } from './equipment-api';
import { formatClock } from './equipment-reading-format';
import {
  emptyNetworkPulse,
  NetworkPulse,
  networkReasonText,
  type NetworkPulseInput,
  type NetworkPulseReading,
} from './network-pulse-context';

function normalizePulse(input: NetworkPulseInput): NetworkPulseReading {
  if (typeof input === 'string') {
    return { ...emptyNetworkPulse, network: input };
  }
  return {
    network: input.network || '',
    since: input.since || '',
    reason: input.reason || '',
    reasonInterface: input.reasonInterface || '',
    online: input.online || 0,
  };
}

function useNetworkPulseRead(p: {
  profile: string;
  activation: string;
  connected: boolean;
  doc?: Document;
  readers: number;
  publish: (pulse: NetworkPulseInput) => void;
}) {
  const { profile, activation, connected, doc, readers, publish } = p;
  useEffect(() => {
    if (!connected || !profile || !doc || readers) return;
    let generation = 0,
      pending = false,
      stopped = false;
    const read = async () => {
      if (stopped || pending || doc.visibilityState === 'hidden') return;
      pending = true;
      const current = ++generation;
      try {
        const result = await api.list(profile, activation, '', 0, false);
        if (
          !stopped &&
          current === generation &&
          result.code === 'OK' &&
          result.data
        )
          publish({
            network: result.data.pulse_network || '',
            since: result.data.pulse_network_since || '',
            reason: result.data.pulse_reason || '',
            reasonInterface: result.data.pulse_reason_interface || '',
            online: result.data.pulse_online || 0,
          });
      } catch {
        // Service availability is owned by the authenticated session.
      } finally {
        if (current === generation) pending = false;
      }
    };
    const visibility = () => {
      ++generation;
      pending = false;
      void read();
    };
    void read();
    const timer = setInterval(() => void read(), 5000);
    doc.addEventListener('visibilitychange', visibility);
    return () => {
      stopped = true;
      clearInterval(timer);
      doc.removeEventListener('visibilitychange', visibility);
    };
  }, [profile, activation, connected, doc, readers, publish]);
}

export function NetworkPulseProvider(p: {
  profile: string;
  activation: string;
  connected: boolean;
  doc?: Document;
  children: ReactNode;
}) {
  const [stored, setStored] = useState({ key: '', value: emptyNetworkPulse });
  const [readers, setReaders] = useState(0);
  const key = `${p.profile}|${p.activation}`;
  const publish = useCallback(
    (input: NetworkPulseInput) =>
      setStored({ key, value: normalizePulse(input) }),
    [key],
  );
  const register = useCallback(() => {
    setReaders((n) => n + 1);
    return () => setReaders((n) => n - 1);
  }, []);
  useNetworkPulseRead({ ...p, readers, publish });
  const reading = stored.key === key ? stored.value : emptyNetworkPulse;
  return (
    <NetworkPulse.Provider
      value={{
        pulse: reading.network,
        reading,
        publish,
        register,
      }}
    >
      {p.children}
    </NetworkPulse.Provider>
  );
}

const NETWORK_BADGES: Record<
  string,
  { state: string; text: string; title: string }
> = {
  ok: {
    state: 'ok',
    text: 'Conectado à rede',
    title: 'Equipamentos desta empresa respondendo',
  },
  no_response: {
    state: 'sem',
    text: 'Coletor sem rede',
    title: 'Nenhuma queda é registrada nos equipamentos enquanto durar.',
  },
  no_edge: {
    state: 'sem',
    text: 'Sem acesso à rede',
    title:
      'Quem parou de responder fica Sem estado. Nenhuma queda é registrada nos equipamentos enquanto durar.',
  },
  probe_blocked: {
    state: 'sem',
    text: 'Ping sem permissão',
    title:
      'Este computador não tem permissão para enviar ping. Estado indisponível.',
  },
  stopped: {
    state: 'parado',
    text: 'Serviço parado',
    title:
      'O serviço do InfraNet não está respondendo; os dados não se atualizam.',
  },
};

export function NetworkBadge({ connected }: { connected: boolean }) {
  const { pulse, reading } = useContext(NetworkPulse);
  const key = connected ? pulse : 'stopped';
  const badge = NETWORK_BADGES[key] || NETWORK_BADGES.ok;
  const reason = connected ? networkReasonText(reading, formatClock) : '';
  return (
    <span
      className={`selo-rede ${badge.state}`}
      role="status"
      aria-live="polite"
      title={badge.title}
    >
      <span>{badge.text}</span>
      {reason && <small>{reason}</small>}
    </span>
  );
}
