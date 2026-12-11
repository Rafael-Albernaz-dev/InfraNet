import { createContext } from 'react';

export type NetworkPulseReading = {
  network: string;
  since?: string;
  reason?: string;
  reasonInterface?: string;
  online: number;
};

export type NetworkPulseInput = string | Partial<NetworkPulseReading>;

export const emptyNetworkPulse: NetworkPulseReading = {
  network: '',
  since: '',
  reason: '',
  reasonInterface: '',
  online: 0,
};

const VPN_PREFIXES = ['ppp', 'tun', 'tap', 'wg'];

export function interfaceDisplayName(name: string): string {
  const lower = name.toLowerCase();
  if (VPN_PREFIXES.some((prefix) => lower.startsWith(prefix))) {
    return `Conexão VPN (${name})`;
  }
  return `Interface ${name}`;
}

export function networkReasonText(
  reading: NetworkPulseReading,
  formatClock: (value?: string) => string,
): string {
  if (reading.network === 'no_response') {
    if (reading.reason === 'gateway_silent') {
      const clock = formatClock(reading.since);
      return clock
        ? `Desde ${clock} · gateway do servidor sem resposta`
        : 'Gateway do servidor sem resposta';
    }
    if (reading.reason === 'local_offline') {
      return 'Este computador está sem conexão de rede.';
    }
    const clock = formatClock(reading.since);
    return clock
      ? `Nenhum equipamento monitorado respondeu desde ${clock}.`
      : 'Nenhum equipamento monitorado respondeu.';
  }
  if (reading.network === 'no_edge') {
    if (reading.reason === 'vpn_down' && reading.reasonInterface) {
      return `${interfaceDisplayName(reading.reasonInterface)} desligada neste computador.`;
    }
    const clock = formatClock(reading.since);
    return clock
      ? `Nenhum roteador de borda responde desde ${clock}.`
      : 'Nenhum roteador de borda responde.';
  }
  return '';
}

const noop = () => {};

export const NetworkPulse = createContext<{
  pulse: string;
  reading: NetworkPulseReading;
  lastGoodAt?: number;
  publish: (pulse: NetworkPulseInput) => void;
  register: () => () => void;
}>({
  pulse: '',
  reading: emptyNetworkPulse,
  publish: noop,
  register: () => noop,
});
