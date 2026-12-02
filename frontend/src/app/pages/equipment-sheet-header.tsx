import { useContext } from 'react';
import { ConsoleWorkspaceContext } from '../../features/terminal/console-context';
import { supportsTerminal } from '../../features/terminal/terminal-device';
import { RadioRoles } from '../../features/equipment/radio-contract';
import { equipmentAPI as api } from '../../features/equipment/equipment-api';
import { equipmentType } from '../../features/equipment/equipment-layout';
import { useDisplayNow } from '../../features/equipment/equipment-snapshot';
import { latestSavedReading } from '../../features/equipment/equipment-reading-format';
import { driverOwners } from '../../features/equipment/equipment-role-options';
import { equipmentReadBlocked } from './equipment-query-policy';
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

import type { Props } from './equipment-detail';

type HeaderProps = {
  p: Props;
  tab: string;
  isRadio: boolean;
  back: () => void;
  setRadioActions: React.Dispatch<React.SetStateAction<HTMLDivElement | null>>;
};
function headerActionLabel(p: Props) {
  if (p.job?.state === 'RUNNING') return 'Parar';
  return 'Atualizar';
}
function runHeaderAction(p: Props) {
  if (p.job?.state === 'RUNNING')
    void p.perform(
      () => api.cancel(p.profile, p.activation, p.job!.id),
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
  return (
    <Button
      kind="primary"
      disabled={p.job?.state === 'RUNNING' ? p.locked : equipmentReadBlocked(p)}
      onClick={() => runHeaderAction(p)}
    >
      {headerActionLabel(p)}
    </Button>
  );
}
function readingAge(at: string, now = Date.now()) {
  return at
    ? `há ${formatDuration(Math.max(0, now - Date.parse(at)) / 1000)}`
    : 'Ainda sem leitura';
}
export function EquipmentSheetHeader(props: HeaderProps) {
  const { p } = props,
    device = p.selected,
    role = device.role || 'other';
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
          {role !== RadioRoles.ap && device.name + ' · '}
          {equipmentType(role)}
          {device.group_path && ` · ${device.group_path}`} ·{' '}
          {(role === RadioRoles.ap ||
            state === noAccessState ||
            state === searchingState) && (
            <>
              <EquipmentStateLabel device={device} now={p.displayNow} /> ·{' '}
            </>
          )}
          {saved.version || 'Não informado nesta leitura'} ·{' '}
          {saved.at ? `atualizado ${age}` : age}
        </>
      }
    >
      <EquipmentConsoleActions device={device} locked={p.locked} />
      <EquipmentHeaderActions {...props} />
    </PageHeader>
  );
}

function EquipmentConsoleActions({
  device,
  locked,
}: {
  device: Props['selected'];
  locked: boolean;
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
      {console && (
        <Button
          disabled={locked || !device.active || !device.address}
          onClick={() =>
            console.ping({
              target: { device: device.id },
              address: device.address,
              via: 'Deste computador',
            })
          }
        >
          Ping
        </Button>
      )}
    </>
  );
}
