import { RadioRoles } from '../../features/equipment/radio-contract';
import { equipmentAPI as api } from '../../features/equipment/equipment-api';
import { equipmentType } from '../../features/equipment/equipment-layout';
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
function readingAge(at: string) {
  return at
    ? `há ${formatDuration(Math.max(0, Date.now() - Date.parse(at)) / 1000)}`
    : 'Ainda sem leitura';
}
export function EquipmentSheetHeader(props: HeaderProps) {
  const { p, back } = props,
    device = p.selected,
    role = device.role || 'other';
  const saved = latestSavedReading(device);
  const age = readingAge(saved.at);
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
      <Button onClick={back}>Voltar</Button>
      <EquipmentHeaderActions {...props} />
    </PageHeader>
  );
}
