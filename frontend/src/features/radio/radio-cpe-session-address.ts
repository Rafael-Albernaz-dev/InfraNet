export function cpeSessionAddressState(
  registeredAddress: string,
  sessionAddress: string,
  networkMode?: string,
) {
  if (!sessionAddress || !registeredAddress) return 'unavailable';
  if (networkMode === 'bridge') return 'customer-router';
  return sessionAddress === registeredAddress ? 'same-address' : 'mismatch';
}

export function cpeSessionAddressHint(
  state: ReturnType<typeof cpeSessionAddressState>,
) {
  if (state === 'customer-router') return 'IP do roteador do cliente';
  if (state === 'same-address') return 'é o IP desta CPE';
  return '';
}
