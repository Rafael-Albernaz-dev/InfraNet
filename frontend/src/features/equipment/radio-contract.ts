// Wire values owned by equipment, represented at the UI contract boundary.
// These constants carry protocol values; driver admission remains in the local service.
export const RadioFamilies = {
  automatic: 'auto',
  standalone: 'auto-avulso',
  unsupported: 'unsupported',
  routerOSWirelessV6: 'routeros-wireless-v6',
  airOSV6: 'airos-v6',
  intelbrasWOM: 'intelbras-wom',
} as const;
export const RadioRoles = { ap: 'ap', cpe: 'cpe', ptp: 'ptp' } as const;
export const RadioModes = {
  once: 'once',
  measure: 'measure',
  live: 'live',
  index: 'index',
  registration: 'registration',
} as const;
export const RadioTransports = { ssh: 'ssh' } as const;
export const RadioCodes = {
  CPE_SEARCHING: 'RADIO_CPE_SEARCHING',
  CPE_UNREACHABLE: 'RADIO_CPE_UNREACHABLE',
  CPE_LINK_MISMATCH: 'RADIO_CPE_LINK_MISMATCH',
  REMOTE_AUTH_FAILED: 'REMOTE_AUTH_FAILED',
  SSH_AUTH_METHOD_UNSUPPORTED: 'SSH_AUTH_METHOD_UNSUPPORTED',
  SSH_NEGOTIATION_FAILED: 'SSH_NEGOTIATION_FAILED',
  UNSUPPORTED: 'UNSUPPORTED',
} as const;

export const automaticMACTrust = 'automatic-mac-proof';

// Configuration origin is a separate enum at the shared equipment wire boundary.
export const ConfigOrigins = { automatic: 'auto', manual: 'manual' } as const;
