import { useContext } from 'react';
import { ConsoleWorkspaceContext } from '../../features/terminal/console-context';
import { supportsTerminal } from '../../features/terminal/terminal-device';
import { RadioRoles } from '../../features/equipment/radio-contract';
import { equipmentAPI as api } from '../../features/equipment/equipment-api';
import { equipmentType } from '../../features/equipment/equipment-layout';
import { useDisplayNow } from '../../features/equipment/equipment-snapshot';
import { latestSavedReading } from '../../features/equipment/equipment-reading-format';
import { driverOwners } from '../../features/equipment/equipment-role-options';
import {
  equipmentReadBlocked,
  runningEquipmentQuery,
} from './equipment-query-policy';
import { formatDuration } from '../../features/equipment/network-format';
import { Button } from '../../shared/ui/Button';
import { EquipmentStateLabel } from '../../features/equipment/equipment-state-label';
import {
  noAccessState,
  searchingState,
  equipmentDisplayState,
} from '../../features/equipment/equipment-access-state';
import { PageHeader } from '../../shared/ui/PageHeader';
import { useWorkspace } from '../../shared/workspace-context';

import { EventLogContext } from './event-log-context';
import type { Props } from './equipment-detail';

type HeaderProps = {
  p: Props;
  tab: string;
  isRadio: boolean;
  back: () => void;
  setRadioActions: React.Dispatch<React.SetStateAction<HTMLDivElement | null>>;
};
function runHeaderAction(p: Props) {
  const job = runningEquipmentQuery(p);
  if (job)
    void p.perform(
      () => api.cancel(p.profile, p.activation, job.id),
      (r) => p.setJob(r.data?.job),
      false,
    );
  else
    void p.startOperation(
      p.selected.fingerprint ? 'query' : 'inspect',
      p.selected,
    );
}
function EquipmentHeaderActions({
  p,
  tab,
  isRadio,
  setRadioActions,
}: HeaderProps) {
  if (!p.selected.fingerprint || driverOwners[p.selected.role || ''])
    return null;
  if (isRadio || tab === 'PPP' || tab === 'Serviços')
    return <div ref={setRadioActions} className="actions header-actions" />;
  const running = runningEquipmentQuery(p);
  return (
    <Button
      kind="primary"
      disabled={running ? p.locked : equipmentReadBlocked(p)}
      onClick={() => runHeaderAction(p)}
    >
      {running ? 'Parar' : 'Atualizar'}
    </Button>
  );
}
function readingAge(at: string, now = Date.now()) {
  return at
    ? `há ${formatDuration(Math.max(0, now - Date.parse(at)) / 1000)}`
    : 'Ainda sem leitura';
}
function includeDeviceName(role: string, eventLog: boolean) {
  return !eventLog && role !== RadioRoles.ap && role !== 'concentrator';
}
function showEquipmentState(
  role: string,
  state: string | undefined,
  eventLog: boolean,
) {
  return (
    eventLog ||
    role === RadioRoles.ap ||
    role === 'concentrator' ||
    state === noAccessState ||
    state === searchingState
  );
}
export function EquipmentSheetHeader(props: HeaderProps) {
  const { p } = props,
    device = p.selected,
    role = device.role || 'other';
  const focus = useContext(EventLogContext);
  const eventLog = props.tab === 'Log' && focus?.deviceId === device.id;
  const concentrator = role === 'concentrator';
  const sampledNow = useDisplayNow(concentrator ? 1000 : 0);
  const now = concentrator ? sampledNow : undefined;
  const saved = latestSavedReading(device, now);
  const age = readingAge(saved.at, now);
  const state = equipmentDisplayState(device, p.displayNow);
  return (
    <PageHeader
      title={device.name}
      meta={
        <>
          {includeDeviceName(role, eventLog) && device.name + ' · '}
          {equipmentType(role)}
          {device.group_path && ` · ${device.group_path}`} ·{' '}
          {showEquipmentState(role, state, eventLog) && (
            <>
              <EquipmentStateLabel device={device} now={p.displayNow} /> ·{' '}
            </>
          )}
          {saved.version || 'Não informado nesta leitura'} ·{' '}
          {saved.at ? `atualizado ${age}` : age}
        </>
      }
    >
      <EquipmentConsoleActions
        device={device}
        locked={p.locked}
        showPing={!eventLog}
      />
      <EquipmentHeaderActions {...props} />
    </PageHeader>
  );
}

function EquipmentConsoleActions({
  device,
  locked,
  showPing,
}: {
  device: Props['selected'];
  locked: boolean;
  showPing: boolean;
}) {
  const console = useContext(ConsoleWorkspaceContext);
  const ws = useWorkspace();
  return (
    <>
      {ws?.openAI && (
        <Button
          title="Perguntar à IA sobre este equipamento"
          onClick={() => ws.openAI?.(device.name)}
        >
          Perguntar à IA
        </Button>
      )}
      {console && supportsTerminal(device) && (
        <Button
          disabled={
            locked ||
            !device.active ||
            !device.fingerprint ||
            !device.credential_id
          }
          onClick={() => console.terminal(device)}
        >
          Terminal
        </Button>
      )}
      {console && showPing && (
        <Button
          disabled={locked || !device.active || !device.address}
          onClick={() =>
            console.ping({
              target: { device: device.id },
              address: device.address,
            })
          }
        >
          Ping
        </Button>
      )}
    </>
  );
}
