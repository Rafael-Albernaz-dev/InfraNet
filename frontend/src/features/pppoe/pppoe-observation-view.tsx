import type { PPRow } from '../../platform/wails/presentation';
import type { ReactNode } from 'react';

import { DeviceMonitoring } from './device-monitoring';
import { PPP_SESSIONS_FOOTER } from './ppp-columns';
import { PPPoEDiagnostics } from './pppoe-diagnostics';
import { PPPoEObsActions, PPPoESessionsTable } from './pppoe-sessions-view';
import { usePPPoEState } from './pppoe-state';
import type { PPPoERefs } from './pppoe-state';

type State = ReturnType<typeof usePPPoEState>;
function PPPoESessionsSection(p: {
  s: State;
  refs: PPPoERefs;
  detailTriggerRef: React.MutableRefObject<HTMLElement | null>;
  disabled: boolean;
  openEquipment?: (id: string) => void;
  actions: ReactNode;
  onOpenSession: (row: PPRow) => void;
  onFocusOrigin: (element: HTMLElement) => void;
}) {
  const { s, detailTriggerRef } = p;
  if (!s.current) return null;
  return (
    <>
      {p.actions}
      {s.pageState === 'loading' && (
        <p role="status">Carregando página armazenada…</p>
      )}
      <PPPoESessionsTable
        rows={s.rows}
        control={s}
        profile={s.profile}
        activation={s.activation}
        deviceId={s.device.id}
        device={s.device}
        blocked={p.disabled}
        observation={s.current.observation_id}
        openEquipment={p.openEquipment}
        fastTrack={s.fastTrack}
        contextOmitted={s.current.context_omitted}
        onDetail={(row, trigger) => {
          detailTriggerRef.current = trigger;
          p.onFocusOrigin(trigger);
          s.select(undefined);
          s.setError('');
          p.onOpenSession(row);
        }}
      />
      {s.pageState === 'ready' && !s.rows.length && (
        <p>
          {s.current.count === 0
            ? 'Nenhuma sessão ativa nesta leitura completa.'
            : 'Nenhuma sessão corresponde aos filtros.'}
        </p>
      )}
      <p className="muted">{PPP_SESSIONS_FOOTER}</p>
    </>
  );
}
export function PPPoETabContent(p: {
  s: State;
  refs: PPPoERefs;
  disabled: boolean;
  readBlockReason?: string;
  openEquipment?: (id: string) => void;
  onOpenSession: (row: PPRow) => void;
  onFocusOrigin: (element: HTMLElement) => void;
}) {
  const { s, refs, disabled, openEquipment } = p;
  return (
    <>
      {s.tab === 'monitoring' && (
        <DeviceMonitoring
          profile={s.profile}
          activation={s.activation}
          device={s.device}
        />
      )}
      {(s.tab === 'catalog' || s.tab === 'radius') && (
        <PPPoEDiagnostics
          key={s.context + '|' + s.tab}
          profile={s.profile}
          activation={s.activation}
          device={s.device}
          scope={s.tab}
          blocked={disabled}
          blockReason={p.readBlockReason || pppReadBlockReason(s)}
        />
      )}
      {s.current && s.tab === 'sessions' && (
        <PPPoESessionsSection
          s={s}
          refs={refs}
          detailTriggerRef={refs.detailTriggerRef}
          disabled={disabled}
          openEquipment={openEquipment}
          onOpenSession={p.onOpenSession}
          onFocusOrigin={p.onFocusOrigin}
          actions={
            <PPPoEObsActions
              {...s}
              deviceId={s.device.id}
              current={s.current}
              blocked={s.blockedCount}
              base=""
              disabled={disabled}
              exportControlRef={refs.exportControlRef}
              csvExportControlRef={refs.csvExportControlRef}
              lifeRef={refs.lifeRef}
              exportFocusRef={refs.exportFocusRef}
            />
          }
        />
      )}
    </>
  );
}

function pppReadBlockReason(s: State) {
  if (s.job) return 'Coleta em andamento neste equipamento.';
  return s.busy ? 'Operação em andamento.' : undefined;
}
