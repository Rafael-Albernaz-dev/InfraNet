export type EventDestination = {
  id: string;
  label: string;
  log?: boolean;
  deviceId?: string;
};

export function eventRoute(event: EventDestination): string {
  if (event.log && event.deviceId) {
    const query = new URLSearchParams({
      aba: 'Log',
      sub: 'Log',
      evento: event.id,
      titulo: event.label,
    });
    return `ficha/${encodeURIComponent(event.deviceId)}?${query}`;
  }
  const params = new URLSearchParams({ id: event.id, titulo: event.label });
  return `eventos/${event.log ? 'log' : 'ficha'}?${params}`;
}

export function eventAIScope(event: EventDestination): string {
  return `evento:${event.id}|${event.label}`;
}
