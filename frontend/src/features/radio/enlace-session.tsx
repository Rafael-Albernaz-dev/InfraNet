import { useState } from 'react';
import type { ReactNode } from 'react';
import { Button } from '../../shared/ui/Button';
import { DataBlock } from '../../shared/ui/DataBlock';
import type { DataState } from '../../shared/ui/DataBlock';
import { InterfaceAPDialog } from '../equipment/interface-aps';
import { equipmentMessage } from '../equipment/equipment-api';
import { PPPCatalogPanel } from '../pppoe/ppp-catalog-panel';
import { PPPReadingAge } from '../pppoe/ppp-reading-age';
import { enlaceFailureMessage } from './enlace-failure-message';
import type { RadioLinkPanelProps } from './radio-link-props';
import {
  useEnlaceSession,
  type EnlaceSessionState,
} from './enlace-session-state';
import { StoredRadioLinkPanel } from './stored-radio-link-panel';
import { EnlaceSessionContent } from './enlace-session-content';
import { BindCPE } from './cpe-bind-dialog';
import { EnlaceObservedStation } from './enlace-observed-station';
import type { EnlaceView } from '../equipment/radio-api';
import { CompactLinkedEnlace } from './enlace-linked-summary';
export function SessionEnlace(p: RadioLinkPanelProps) {
  const { mount, ...state } = useEnlaceSession(p);
  const [modal, setModal] = useState(false);
  const [manual, setManual] = useState(false);
  const v = state.view;
  if (p.compact) {
    return (
      <>
        <span ref={mount} hidden />
        <SessionEnlaceSummary panel={p} state={state} />
      </>
    );
  }
  const shown = v && (v.link || observedSingleAP(v));
  const content = (
    <EnlaceSessionBody
      panel={p}
      state={state}
      openInterface={() => setModal(true)}
    />
  );
  const local = ['unlinked', 'offline'].includes(v?.state || '');
  return (
    <section aria-label="Enlace rádio" ref={mount}>
      {shown ? (
        <EnlaceObservedStation panel={p} view={v} refresh={state.refresh}>
          {v.state === 'mounting' ? (
            content
          ) : (
            <SessionBindCPE panel={p} view={v} />
          )}
        </EnlaceObservedStation>
      ) : (
        <DataBlock
          title="Enlace"
          source={local ? 'local' : 'SSH'}
          data={enlaceData(state, content)}
          readStatus={
            !state.view && !state.error ? state.readStatus : undefined
          }
        />
      )}
      <div className="sp10" />
      <PPPCatalogPanel
        profile={p.profile}
        activation={p.activation}
        device={p.device.id}
        screen="servers"
        openEquipment={p.onOpenEquipment}
        concentratorName={p.device.name}
        highlightInterface={v?.interface}
        linkageOnly
      />
      <div className="actions enlace-special-cases">
        <Button onClick={() => setManual((open) => !open)}>
          Vínculo manual (casos especiais)
        </Button>
      </div>
      {manual && <StoredRadioLinkPanel {...p} manual session={false} />}
      {modal && v && (
        <InterfaceAPDialog
          profile={p.profile}
          activation={p.activation}
          concentrator={p.device.id}
          name={p.device.name}
          iface={v.interface}
          close={() => setModal(false)}
          saved={() => {
            setModal(false);
            state.refresh();
          }}
        />
      )}
    </section>
  );
}

function observedSingleAP(view: EnlaceView) {
  return (
    view.choices?.length === 1 &&
    ['suggested', 'mounting', 'failed'].includes(view.state)
  );
}

function EnlaceSessionBody({
  panel,
  state,
  openInterface,
}: {
  panel: RadioLinkPanelProps;
  state: EnlaceSessionState;
  openInterface: () => void;
}) {
  const view = state.view;
  return (
    <>
      {view && (
        <EnlaceSessionContent
          state={state}
          view={view}
          panel={panel}
          link={openInterface}
        />
      )}
      <EnlaceUnavailableAPs view={view} />
    </>
  );
}

function EnlaceUnavailableAPs({ view }: { view?: EnlaceView }) {
  if (!view?.failed?.length) return null;
  return (
    <p role="status">
      APs que não responderam: {view.failed.join(', ')}. Os outros continuam.
    </p>
  );
}

function CompactObservedEnlace({
  panel,
  view,
}: {
  panel: RadioLinkPanelProps;
  view: EnlaceView;
}) {
  const choice = view.choices?.[0];
  return (
    <DataBlock
      title="Enlace"
      source="local"
      age={
        <PPPReadingAge
          at={view.station_observed_at || view.station_signal?.at || undefined}
        />
      }
      data={{
        state: 'ready',
        content: (
          <>
            <p>
              Visto no{' '}
              {choice?.ap_id && panel.onOpenEquipment ? (
                <Button
                  className="link-control"
                  onClick={() => panel.onOpenEquipment?.(choice.ap_id)}
                >
                  {choice.name}
                </Button>
              ) : (
                choice?.name || 'AP'
              )}{' '}
              pelo MAC · sem CPE vinculada.
            </p>
            {view.state === 'failed' && view.reason && (
              <p role="alert">{enlaceFailureMessage(view.reason)}</p>
            )}
            <div className="actions">
              {view.state === 'mounting' ? (
                <span className="spin">Criando a CPE…</span>
              ) : (
                <SessionBindCPE panel={panel} view={view} />
              )}
            </div>
          </>
        ),
      }}
    />
  );
}

function SessionEnlaceSummary({
  panel,
  state,
}: {
  panel: RadioLinkPanelProps;
  state: EnlaceSessionState;
}) {
  const view = state.view;
  const [modal, setModal] = useState(false);
  if (view?.link)
    return <CompactLinkedEnlace panel={panel} view={view} link={view.link} />;
  if (view && !view.link && observedSingleAP(view)) {
    return <CompactObservedEnlace panel={panel} view={view} />;
  }
  if (!view || !['suggested', 'unlinked'].includes(view.state)) return null;
  return (
    <>
      <DataBlock
        title="Enlace"
        source="Cadastro local"
        data={{
          state: 'ready',
          content: (
            <>
              <EnlaceSessionContent
                state={state}
                view={view}
                panel={panel}
                link={() => setModal(true)}
              />
              <SessionBindCPE panel={panel} view={view} />
            </>
          ),
        }}
      />
      {modal && (
        <InterfaceAPDialog
          profile={panel.profile}
          activation={panel.activation}
          concentrator={panel.device.id}
          name={panel.device.name}
          iface={view.interface}
          close={() => setModal(false)}
          saved={() => {
            setModal(false);
            state.refresh();
          }}
        />
      )}
    </>
  );
}

function SessionBindCPE({
  panel,
  view,
}: {
  panel: RadioLinkPanelProps;
  view?: EnlaceView;
}) {
  if (!view || view.link || ['offline', 'duplicate'].includes(view.state))
    return null;
  const choice = view.choices?.length === 1 ? view.choices[0] : undefined;
  const ap = choice?.ap_id || (view.ap_ids?.length === 1 ? view.ap_ids[0] : '');
  if (!ap) return null;
  return (
    <BindCPE
      profile={panel.profile}
      activation={panel.activation}
      blocked={panel.blocked}
      openEquipment={panel.onOpenEquipment}
      label="Vincular a CPE"
      target={{
        ap,
        apName: choice?.name || 'AP da sessão',
        login: view.login,
        mac: view.mac || panel.identity?.caller_id,
        address: view.address,
        concentrator: panel.device.id,
        observation: panel.observation,
        row: panel.row,
      }}
    />
  );
}
function enlaceData(state: EnlaceSessionState, content: ReactNode): DataState {
  if (state.error)
    return {
      state: 'failed',
      reason: equipmentMessage(state.error),
      technical: state.error,
      retry: state.refresh,
    };
  if (!state.view) return { state: 'loading' };
  return { state: 'ready', content };
}
