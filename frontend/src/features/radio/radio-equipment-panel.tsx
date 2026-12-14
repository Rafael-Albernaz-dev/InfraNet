import { APSubTabs } from './ap-subtabs';
import { useAPClientLinksRefresh } from './ap-client-links-refresh';
import { APStationNotice } from './ap-operating-notices';
import { isAPStationMode } from './ap-station-mode';
import { RadioAPPPP } from './radio-ap-ppp';
import {
  equipmentDisplayState,
  noAccessState,
  searchingState,
} from '../equipment/equipment-access-state';
import { RadioCPEAccessSummary } from './radio-cpe-access-summary';
import { RadioCPEClient } from './radio-cpe-client';
import type { RefreshOpeningRef } from '../equipment/use-refresh-on-open';
import {
  useAPRegistrationRefresh,
  useCPEReadingRefresh,
  useRadioHeaderReading,
  useRadioTabRefresh,
} from './automatic-tab-refresh';
import { equipmentRadioError } from './radio-equipment-status';
import { StateNotice } from '../../shared/ui/StateNotice';
import { isWebRadioReading, radioWebGuide } from './radio-reading-source';
import { EquipmentRadioChain } from './equipment-radio-chain';
import type { Device } from '../equipment/equipment-api';
import {
  RadioEquipmentLimits,
  RadioEquipmentInterfaces,
} from './radio-equipment-parts';
import { useState } from 'react';
import { createPortal } from 'react-dom';
import { Button } from '../../shared/ui/Button';
import { DataBlock } from '../../shared/ui/DataBlock';
import { RadioEquipmentView } from './radio-equipment-views';
import {
  RadioCodes,
  RadioFamilies,
  RadioModes,
  RadioRoles,
} from '../equipment/radio-contract';
import { radioMessage } from './radio-messages';
import type { RadioReading } from '../equipment/radio-api';
import { RadioCredentialRecovery } from './radio-credential-recovery';
import {
  createEquipmentPage,
  useCompletedEquipmentRefresh,
  useRadioEquipmentState,
  useStoredEquipmentRadio,
} from './radio-equipment-state';
import type {
  RadioEquipmentProps,
  RadioEquipmentState,
} from './radio-equipment-state';
type ReadyEquipment = RadioEquipmentState & { reading: RadioReading };
function viewOffersReopen(
  { reading, device }: RadioEquipmentState,
  tab: string,
) {
  if (!reading || (tab !== 'Clientes' && tab !== 'Rádio')) return false;
  return (
    reading.family !== RadioFamilies.unsupported ||
    device.role === RadioRoles.ap
  );
}
function RadioEquipmentMessages({
  state,
  tab,
}: {
  state: RadioEquipmentState;
  tab: string;
}) {
  const { radio, reading, credentialRefused } = state,
    page = createEquipmentPage(state),
    offerReopen =
      radio.error &&
      !radio.busy &&
      !(credentialRefused && !reading) &&
      !viewOffersReopen(state, tab);
  if (tab === 'Cliente') return null;
  return (
    <>
      {reading && isWebRadioReading(reading) && (
        <StateNotice>
          <span className="st-aviso">SSH desligado.</span> O app está lendo pela
          web, só leitura. Para ligar o SSH, abra {radioWebGuide(reading)}.
        </StateNotice>
      )}
      {offerReopen && (
        <Button
          type="submit"
          className={!reading ? 'primary' : ''}
          onClick={() => void page(0, true)}
        >
          Reabrir rádio armazenado
        </Button>
      )}
      {!reading &&
        !radio.busy &&
        !radio.error &&
        !storedUnsupported(state) &&
        !isAPStationMode(state) && (
          <p>Nenhuma leitura de rádio salva. Consulte o destino cadastrado.</p>
        )}
    </>
  );
}
function RadioEquipmentReading({
  state,
  tab,
  subTab,
  onSubTab,
  start,
}: {
  state: ReadyEquipment;
  tab: string;
  subTab?: string;
  onSubTab?: (next: string) => void;
  start: () => void;
}) {
  return (
    <RadioEquipmentView
      state={state}
      tab={tab}
      subTab={subTab}
      onSubTab={onSubTab}
      retry={start}
      limits={<RadioEquipmentLimits state={state} />}
      interfaces={<RadioEquipmentInterfaces state={state} />}
    />
  );
}
type RadioBodyProps = {
  state: RadioEquipmentState;
  start: () => void;
  tab: string;
  subTab?: string;
  onSubTab?: (next: string) => void;
};
function RadioOperationalFeedback({
  state,
  hidden,
  tab,
}: {
  state: RadioEquipmentState;
  hidden: boolean;
  tab: string;
}) {
  const { radio } = state;
  return (
    <>
      {state.credentialRefused && (
        <RadioCredentialRecovery
          profile={state.profile}
          activation={state.activation}
          deviceID={state.device.id}
          initialMessage=""
          observed={(next) =>
            state.setCurrentDevice((current) =>
              next.revision >= current.revision ? next : current,
            )
          }
          changed={(next) => {
            state.setCurrentDevice(next);
            radio.setError('');
            radio.setView(undefined);
          }}
        />
      )}
      {hidden && radio.error && (
        <StateNotice error>{equipmentRadioError(state)}</StateNotice>
      )}
      <RadioEquipmentMessages state={state} tab={tab} />
    </>
  );
}
function RadioEquipmentBody({
  state,
  start,
  tab,
  subTab,
  onSubTab,
}: RadioBodyProps) {
  const accessState = equipmentDisplayState(state.device);
  if (
    tab === 'Resumo' &&
    state.device.role === RadioRoles.cpe &&
    (accessState === searchingState ||
      (!state.reading && accessState === noAccessState))
  )
    return <RadioCPEAccessSummary state={state} />;
  const hidden = tab === 'Acesso' || tab === 'Roteador';
  const apMonitoring =
    tab === 'Monitoramento' && state.device.role === RadioRoles.ap;
  return (
    <>
      <RadioOperationalFeedback state={state} hidden={hidden} tab={tab} />
      <div hidden={hidden}>
        {renderRadioTabBody({
          state,
          start,
          tab,
          subTab,
          onSubTab,
          apMonitoring,
        })}
      </div>
    </>
  );
}

function renderRadioTabBody({
  state,
  start,
  tab,
  subTab,
  onSubTab,
  apMonitoring,
}: RadioBodyProps & {
  apMonitoring: boolean;
}) {
  if (tab === 'Cliente') return <RadioCPEClient state={state} />;
  if (state.loading && !state.reading && !apMonitoring) {
    return <DataBlock title="Rádio" source="SSH" data={{ state: 'loading' }} />;
  }
  if (tab === 'Clientes' && isAPStationMode(state)) {
    return (
      <DataBlock
        title="Clientes conectados"
        source="SSH"
        data={{ state: 'ready', content: <APStationNotice /> }}
      />
    );
  }
  if (state.reading || apMonitoring) {
    return (
      <RadioEquipmentReading
        state={{ ...state, reading: state.reading! }}
        tab={tab}
        subTab={subTab}
        onSubTab={onSubTab}
        start={start}
      />
    );
  }
  const identity = <UnstoredRadioIdentity state={state} start={start} />;
  if (tab !== 'Resumo' || state.device.role !== RadioRoles.ap) return identity;
  return (
    <div className="grid">
      {identity}
      <RadioAPPPP state={state} />
    </div>
  );
}

function storedUnsupported(state: RadioEquipmentState) {
  const { last_attempt: attempt, revision } = state.currentDevice;
  return (
    attempt?.code === RadioCodes.UNSUPPORTED &&
    attempt.device_revision === revision
  );
}

function UnstoredRadioIdentity({ state, start }: Omit<RadioBodyProps, 'tab'>) {
  const { radio, blocked } = state;
  const code = storedUnsupported(state) ? RadioCodes.UNSUPPORTED : '';
  const reason = radio.error || (code && radioMessage(code));
  return (
    <DataBlock
      title="Identidade e sistema"
      source="SSH"
      data={
        reason
          ? {
              state: 'failed',
              reason,
              technical: radio.view?.job?.code || code || 'Falha da leitura',
              retry: start,
              disabled: blocked,
            }
          : { state: 'unread', action: start, disabled: blocked }
      }
    />
  );
}
type RadioEquipmentViewProps = RadioEquipmentProps & {
  tab?: string;
  refreshAvailable?: boolean;
  refreshDecision?: RefreshOpeningRef;
  actionHost?: HTMLElement | null;
  chainHost?: HTMLElement | null;
  chainOnly?: boolean;
  linkHost?: HTMLElement | null;
  devices?: Device[];
  openEquipment?: (id: string) => void;
};
function RadioPrimaryAction({
  state,
  start,
}: {
  state: RadioEquipmentState;
  start: () => void;
}) {
  const { busy, background, error } = state.radio;
  return busy && (!background || error) ? (
    <Button kind="primary" onClick={() => void state.radio.stop()}>
      Parar
    </Button>
  ) : (
    <Button kind="primary" disabled={state.blocked} onClick={start}>
      {state.device.fingerprint ? 'Atualizar' : 'Conectar'}
    </Button>
  );
}

function canPollAPClientLinks(props: RadioEquipmentViewProps) {
  return (
    props.refreshAvailable === true &&
    props.device.role === RadioRoles.ap &&
    ((props.tab === 'Clientes' && props.subTab !== 'Desconexões') ||
      props.tab === 'Resumo')
  );
}

export function RadioEquipment(props: RadioEquipmentViewProps) {
  const [doc, setDoc] = useState<Document>();
  const { rootRef, ...state } = useRadioEquipmentState(props, doc);
  useStoredEquipmentRadio(state);
  useCompletedEquipmentRefresh(state);
  useRadioHeaderReading(state.reading, props.onReading);
  useAPClientLinksRefresh(state, canPollAPClientLinks(props), rootRef);
  const { radio } = state;
  const registration =
    props.tab === 'Clientes' &&
    props.subTab !== 'Desconexões' &&
    props.device.role === RadioRoles.ap &&
    Boolean(state.currentDevice.fingerprint);
  const start = () => {
    state.setOffset(0);
    void radio.start(
      registration ? RadioModes.registration : RadioModes.once,
      RadioFamilies.standalone,
    );
  };
  useAPRegistrationRefresh(
    state,
    props.tab === 'Clientes' &&
      props.subTab !== 'Desconexões' &&
      props.device.role === RadioRoles.ap &&
      props.refreshAvailable === true,
    rootRef,
    registration
      ? () =>
          void radio.start(
            RadioModes.registration,
            RadioFamilies.standalone,
            'background',
          )
      : start,
  );
  useRadioTabRefresh(
    state,
    props.tab || 'Rádio',
    props.refreshAvailable === true &&
      props.subTab !== 'Desconexões' &&
      props.subTab !== 'Listas de acesso',
    start,
    props.refreshDecision,
  );
  useCPEReadingRefresh(
    state,
    props.refreshAvailable === true,
    props.tab,
    rootRef,
  );
  return (
    <RadioEquipmentFrame
      props={props}
      state={state}
      attach={(node) => {
        rootRef.current =
          node?.closest<HTMLElement>('.equipment-sheet') || node;
        if (node) setDoc(node.ownerDocument);
      }}
      start={start}
    />
  );
}

function RadioEquipmentFrame({
  props,
  state,
  attach,
  start,
}: {
  props: RadioEquipmentViewProps;
  state: RadioEquipmentState;
  attach: (node: HTMLElement | null) => void;
  start: () => void;
}) {
  const primary = <RadioPrimaryAction state={state} start={start} />;
  return (
    <section ref={attach} aria-label="Rádio do equipamento">
      {props.chainHost &&
        createPortal(
          <EquipmentRadioChain state={state} linkHost={props.linkHost} />,
          props.chainHost,
        )}
      {!props.chainOnly && (
        <RadioTabContent
          state={state}
          start={start}
          tab={props.tab || 'Rádio'}
          apSubTabs={Boolean(props.tab)}
          subTab={props.subTab}
          onSubTab={props.onSubTab}
          primary={primary}
          actionHost={props.actionHost}
        />
      )}
    </section>
  );
}

function RadioTabContent({
  state,
  start,
  tab,
  subTab,
  onSubTab,
  primary,
  actionHost,
  apSubTabs,
}: RadioBodyProps & {
  primary: React.ReactNode;
  actionHost?: HTMLElement | null;
  apSubTabs?: boolean;
}) {
  if (tab === 'Configuração' || tab === 'Log') return null;
  const action = actionHost ? createPortal(primary, actionHost) : primary;
  const body = (
    <>
      {action}
      <RadioEquipmentBody
        state={state}
        start={start}
        tab={tab}
        subTab={subTab}
        onSubTab={onSubTab}
      />
    </>
  );
  if (!apSubTabs || state.device.role !== RadioRoles.ap) return body;
  if (tab === 'Clientes' || tab === 'Rádio')
    return (
      <APSubTabs
        state={state}
        subTab={subTab}
        onSubTab={onSubTab}
        body={body}
        action={action}
        tab={tab}
      />
    );
  return body;
}
