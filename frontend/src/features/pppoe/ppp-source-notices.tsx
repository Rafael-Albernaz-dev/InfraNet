import { formatClock } from '../equipment/equipment-reading-format';
import { StateNotice } from '../../shared/ui/StateNotice';
import type { PPPSessionFreshness } from './ppp-source-freshness';

export function PPPSourceNotices({
  freshness,
}: {
  freshness: PPPSessionFreshness;
}) {
  if (freshness.noneFresh) {
    return (
      <StateNotice>
        {freshness.latestClock
          ? `Sem leitura: nenhum concentrador respondeu desde ${freshness.latestClock}.`
          : 'Sem leitura: nenhum concentrador respondeu.'}
      </StateNotice>
    );
  }
  if (!freshness.stale.length) return null;
  return (
    <>
      {freshness.stale.map((source) => {
        const clock = formatClock(source.read_at);
        return (
          <StateNotice key={source.device_id}>
            {clock
              ? `Sem leitura de ${source.name} desde ${clock}. As sessões dele não aparecem até a próxima leitura.`
              : `Sem leitura de ${source.name}. As sessões dele não aparecem até a próxima leitura.`}
          </StateNotice>
        );
      })}
    </>
  );
}
