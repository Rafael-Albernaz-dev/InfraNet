export type ChartEventMarker = {
  at: number;
  kind: string;
  label: string;
  detail: string;
};

type EventGroup = { x: number; markers: ChartEventMarker[] };

export function markerIcon(kind: string) {
  switch (kind) {
    case 'REBOOT':
    case 'POWER_REBOOT':
      return '↻';
    case 'CONFIG_CHANGE':
      return '✎';
    case 'OFFLINE':
      return '■';
    default:
      return '';
  }
}

export function groupChartEvents(
  markers: ChartEventMarker[],
  position: (at: number) => number,
  width: number,
): EventGroup[] {
  const inset = 8;
  if (width < 2 * inset) return [];
  const events = markers
    .filter((marker) => markerIcon(marker.kind))
    .map((marker) => ({ marker, offset: position(marker.at) }))
    .filter(({ offset }) => offset >= 0 && offset <= width)
    .sort((a, b) => a.offset - b.offset);
  const groups: EventGroup[] = [];
  let previous = -Infinity;
  for (const { marker, offset } of events) {
    const x = Math.max(inset, Math.min(width - inset, offset));
    const group = groups.at(-1);
    if (group && x - previous < 14) group.markers.push(marker);
    else groups.push({ x, markers: [marker] });
    previous = x;
  }
  return groups;
}
