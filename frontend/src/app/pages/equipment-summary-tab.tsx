import { EquipmentLinkedCard } from '../../features/equipment/equipment-linked-card';
import { SummaryAccess } from '../../features/equipment/equipment-summary-common';
import { ConfigSummary } from '../../features/equipment/config-backup';
import { ConcentratorRead } from '../../features/pppoe/pppoe-diag-concentrator-read';
import { ConcentratorSummaryResources } from '../../features/concentrator/concentrator-summary-resources';
import {
  ConcentratorSummaryPools,
  ConcentratorSummaryTraffic,
} from '../../features/concentrator/concentrator-summary-network';
import { hasLiveSummaryResources } from './equipment-summary-refresh';
import type { Props } from './equipment-detail';
import { EquipmentReading } from '../../features/equipment/equipment-reading';
import { queryFailureOwnsDetail } from '../../features/equipment/equipment-query-failure';
import { EquipmentSummaryStatistics } from '../../features/equipment/equipment-summary-statistics';
import {
  equipmentQueryRunning,
  equipmentReadBlocked,
  equipmentReadBlockReason,
  runningEquipmentQuery,
} from './equipment-query-policy';
import { DataBlock } from '../../shared/ui/DataBlock';
import type { PPPoETab } from '../../features/pppoe/pppoe-view-state';

type SummaryProps = {
  p: Props;
  onPPP?: (tab: PPPoETab) => void;
  onAccess?: () => void;
};

export function SummaryTab({ p, onPPP, onAccess }: SummaryProps) {
  if (!p.selected.fingerprint && !p.selected.result)
    return (
      <DataBlock
        title="Equipamento"
        source="SSH"
        data={{
          state: 'empty',
          message:
            'O app tenta sozinho quando o equipamento responder. Ainda sem leitura.',
        }}
      />
    );
  const linkedCard =
    p.selected.role === 'concentrator' ? (
      <EquipmentLinkedCard
        profile={p.profile}
        activation={p.activation}
        device={p.selected}
        devices={p.devices}
        openEquipment={p.openById}
        onViewCPEs={() => onPPP?.('sessions')}
      />
    ) : undefined;
  return p.selected.result ? (
    <EquipmentReading
      device={p.selected}
      focus={false}
      section="summary"
      before={linkedCard}
      traffic={
        linkedCard && (
          <ConcentratorSummaryTraffic
            profile={p.profile}
            activation={p.activation}
            device={p.selected}
          />
        )
      }
      resources={
        hasLiveSummaryResources(p.selected) ? (
          <LiveResources p={p} />
        ) : undefined
      }
      status={{
        refreshing: equipmentQueryRunning(p),
        error: queryFailureOwnsDetail(p) ? p.error : undefined,
        code: p.job?.code,
        retry: () => void p.startOperation('query', p.selected),
        disabled: equipmentReadBlocked(p),
      }}
      statistics={<SummaryStatistics p={p} onPPP={onPPP} onAccess={onAccess} />}
    />
  ) : (
    <>
      {(!p.selected.role || p.selected.role === 'other') && (
        <div className="note">
          Declare o tipo deste equipamento para ver o restante.
        </div>
      )}
      <div className="grid">
        <DataBlock
          title="Equipamento"
          source="SSH"
          data={{
            state: runningEquipmentQuery(p) ? 'loading' : 'unread',
            action: () =>
              void p.startOperation(
                p.selected.fingerprint ? 'query' : 'inspect',
                p.selected,
              ),
            disabled: equipmentReadBlocked(p),
          }}
        />
      </div>
    </>
  );
}

function SummaryStatistics({ p, onPPP, onAccess }: SummaryProps) {
  return (
    <>
      <EquipmentSummaryStatistics
        profile={p.profile}
        activation={p.activation}
        device={p.selected}
        onSessions={onPPP && (() => onPPP('sessions'))}
        onServers={onPPP && (() => onPPP('servers'))}
        onCatalog={onPPP && (() => onPPP('secrets'))}
        onHistory={onPPP && (() => onPPP('history'))}
        onPlans={onPPP && (() => onPPP('profiles'))}
        configuration={<ConfigSummary />}
        pools={
          p.selected.role === 'concentrator' && (
            <ConcentratorSummaryPools
              profile={p.profile}
              activation={p.activation}
              device={p.selected}
              blockReason={equipmentReadBlockReason(p)}
            />
          )
        }
      />
      <SummaryAccess
        device={p.selected}
        edit={onAccess}
        credential={
          p.credentials.find((c) => c.id === p.selected.credential_id)?.alias
        }
      />
    </>
  );
}

function LiveResources({ p }: { p: Props }) {
  return (
    <ConcentratorRead
      profile={p.profile}
      activation={p.activation}
      device={p.selected}
      scope="conc-summary"
      title="Recursos e saúde"
      blockReason={equipmentReadBlockReason(p)}
      embedded
    >
      {(result) => <ConcentratorSummaryResources result={result} />}
    </ConcentratorRead>
  );
}
