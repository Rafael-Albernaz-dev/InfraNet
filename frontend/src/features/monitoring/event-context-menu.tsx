import { useContext } from 'react';
import type { EventRow } from '../../platform/wails/events';
import { workspaceAPI } from '../../platform/wails/workspace';
import { eventAIScope, eventRoute } from '../../shared/event-navigation';
import {
  ContextMenu,
  type ContextMenuEntry,
} from '../../shared/ui/ContextMenu';
import {
  deviceRoute,
  sessionRoute,
  useWorkspace,
} from '../../shared/workspace-context';
import {
  DeviceConsoleContext,
  type DeviceConsoleActions,
} from '../../shared/device-console-context';
import { eventDetailText } from './events-format';
import {
  eventDestination,
  eventLogUnavailable,
  type EventMenuTarget,
} from './event-actions';

function item(
  id: string,
  label: string,
  onSelect: () => void,
  shortcut?: string,
): Extract<ContextMenuEntry, { kind: 'item' }> {
  return { kind: 'item', id, label, onSelect, shortcut };
}

function deviceEventItems(
  row: EventRow,
  ws: ReturnType<typeof useWorkspace>,
  console: DeviceConsoleActions | undefined,
) {
  if (!row.device_id) return [];
  const device = ws?.resolveDeviceTarget?.(row.device_id);
  const target = device ?? { id: row.device_id, name: row.device };
  const unavailable = !console || device?.active === false;
  const details = [
    item('event-device', `Abrir ${target.name}`, () =>
      ws?.openRoute?.(deviceRoute(row.device_id)),
    ),
    {
      ...item('event-ping', `Ping em ${target.name}`, () =>
        console?.ping(target),
      ),
      disabled: unavailable,
    },
    {
      ...item('event-terminal', `Terminal em ${target.name}`, () =>
        console?.terminal(target),
      ),
      disabled: unavailable,
    },
  ];
  if (row.subject_kind === 'client' && row.subject) {
    details.push(
      item('event-client', `Abrir ${row.subject}`, () =>
        ws?.openRoute?.(sessionRoute(row.subject, row.device_id)),
      ),
    );
  }
  return details;
}

export function EventContextMenu(p: {
  target: EventMenuTarget;
  onClose: () => void;
  filter: (key: 'kind' | 'device', value: string) => void;
  singleDevice?: boolean;
}) {
  const ws = useWorkspace();
  const console = useContext(DeviceConsoleContext);
  const { row, x, y, restoreFocus } = p.target;
  const event = eventDestination(row);
  const route = eventRoute(event);
  const logReason = eventLogUnavailable(row);
  const entries: ContextMenuEntry[] = [
    item('event-open', 'Abrir', () => ws?.openRoute?.(route), 'Enter'),
    item(
      'event-new-tab',
      'Abrir em nova aba',
      () => ws?.openInNewTab(route, event.label, false),
      'Ctrl+clique',
    ),
    item('event-new-window', 'Abrir em nova janela', () =>
      ws?.openInNewWindow(route),
    ),
    { kind: 'separator' },
    item('event-ask', 'Perguntar à IA sobre este evento', () =>
      ws?.openAI?.(eventAIScope(event)),
    ),
    {
      ...item('event-log', 'Ver no log do equipamento', () =>
        ws?.openRoute?.(eventRoute({ ...event, log: true })),
      ),
      disabled: Boolean(logReason),
      title: logReason || undefined,
    },
    { kind: 'separator' },
    ...deviceEventItems(row, ws, console),
    ...(row.device_id ? [{ kind: 'separator' } as const] : []),
    item('event-filter-kind', 'Mostrar só este tipo', () =>
      p.filter('kind', row.kind),
    ),
    ...(!p.singleDevice && row.device_id
      ? [
          item('event-filter-device', 'Mostrar só este equipamento', () =>
            p.filter('device', row.device_id),
          ),
        ]
      : []),
    { kind: 'separator' },
    item('event-copy', 'Copiar resumo', () => {
      void workspaceAPI.copyText(
        [event.label, row.device, row.subject, eventDetailText(row)]
          .filter(Boolean)
          .join(' · '),
      );
    }),
  ];
  return (
    <ContextMenu
      label="Ações do evento"
      header={event.label}
      wrapHeader
      x={x}
      y={y}
      items={entries}
      onClose={() => {
        p.onClose();
        restoreFocus?.focus();
      }}
    />
  );
}
