import { PPPMenu } from './pppoe-with-link';
import { EquipmentGroups } from '../../features/equipment/equipment-groups';
import {
  EquipmentBanners,
  EquipmentDialogs,
} from '../../features/equipment/equipment-surfaces';
import { useContext, useEffect, useLayoutEffect, useRef } from 'react';
import { DetailTitle } from '../../shared/ui/DetailTitle';
import { Button } from '../../shared/ui/Button';
import { equipmentAPI as api } from '../../features/equipment/equipment-api';
import { EquipmentDetailPane } from './equipment-detail';
import { EquipmentInventoryPane } from '../../features/inventory/equipment-inventory';
import { EquipmentTrash } from '../../features/inventory/equipment-trash';
import { useEquipmentState } from '../../features/equipment/equipment-state';
import { useWorkspace } from '../../shared/workspace-context';
import { EquipmentCredentials } from '../../features/equipment/equipment-credentials';
import { AddEquipment } from '../../features/equipment/add-equipment';
import { useState } from 'react';
import { SessionRoute } from '../../features/equipment/session-navigation';
import type { SessionRouteTarget } from '../../features/equipment/session-navigation';
import { APClientWorkspace } from './ap-client-workspace';

type EquipmentCapabilityProps = {
  s: ReturnType<typeof useEquipmentState>;
  profile: string;
  activation: string;
  connected: boolean;
  primaryInHeader: boolean;
  credentialsPage?: boolean;
  groupsPage?: boolean;
  trashPage?: boolean;
  pppPage?: boolean;
  addPage?: boolean;
  reloadTick?: number;
  editRequest?: { id: string; seq: number };
  onAdd?: () => void;
  onAddBack?: () => void;
  locked: boolean;
  trustOpen: boolean;
  onBackReady?: (back?: () => void) => void;
  setSurface: (surface: HTMLDivElement | null) => void;
};

function renderEquipmentContent(
  p: Omit<EquipmentCapabilityProps, 'setSurface'>,
) {
  const { s, profile, activation, connected, primaryInHeader, locked } = p;
  if (p.addPage) {
    return (
      <AddEquipment
        key={[profile, activation].join('|')}
        s={s}
        profile={profile}
        activation={activation}
        locked={locked}
        back={() => p.onAddBack?.()}
      />
    );
  }
  if (p.trashPage) {
    return (
      <EquipmentTrash
        profile={profile}
        activation={activation}
        connected={connected}
        locked={locked}
        onRestored={() => s.reload((n) => n + 1)}
      />
    );
  }
  if (p.credentialsPage) {
    return (
      <EquipmentCredentials
        s={s}
        profile={profile}
        activation={activation}
        locked={locked}
      />
    );
  }
  return (
    <>
      {p.groupsPage && !s.detailOpen && (
        <EquipmentGroups
          s={s}
          profile={profile}
          activation={activation}
          locked={locked}
        />
      )}
      <div hidden={p.groupsPage}>
        <EquipmentInventoryPane
          key={[profile, activation].join('|')}
          {...s}
          profile={profile}
          activation={activation}
          connected={connected}
          primaryInHeader={primaryInHeader}
          locked={locked}
          onAdd={p.onAdd}
        />
      </div>
      {s.selected && s.detailOpen && (
        <EquipmentDetailPane
          {...s}
          key={s.selected.id}
          selected={s.selected}
          connected={connected}
          locked={locked}
          profile={profile}
          activation={activation}
          onBackReady={p.onBackReady}
        />
      )}
    </>
  );
}

function EquipmentCapabilityBody({
  setSurface,
  ...p
}: EquipmentCapabilityProps) {
  const { s, profile, activation, locked } = p;
  const session = useContext(SessionRoute);
  const ppp = p.pppPage || session?.target?.originPPP;

  return (
    <APClientWorkspace
      profile={profile}
      activation={activation}
      openSession={s.openSession}
      openEquipment={s.openById}
    >
      {ppp ? (
        <EquipmentPPPBody {...p} setSurface={setSurface} />
      ) : (
        <div className="equipment-capability" ref={setSurface}>
          <EquipmentBanners s={s} locked={locked} trustOpen={p.trustOpen} />
          <div>{renderEquipmentContent(p)}</div>
          {s.detailOpen && !s.selected && (
            <p role="status">Carregando equipamento…</p>
          )}
          <EquipmentJobProgress
            s={s}
            profile={profile}
            activation={activation}
          />
          <EquipmentDialogs {...p} />
        </div>
      )}
    </APClientWorkspace>
  );
}

function EquipmentJobProgress({
  s,
  profile,
  activation,
}: {
  s: ReturnType<typeof useEquipmentState>;
  profile: string;
  activation: string;
}) {
  return (
    <>
      {s.job?.state === 'RUNNING' && (
        <div className="note" role="status">
          {s.job.kind === 'trust.inspect'
            ? 'Conferindo chave SSH sem enviar senha…'
            : 'Leitura em curso…'}{' '}
          <Button
            onClick={() =>
              void s.perform(
                () => api.status(profile, activation, s.job!.id),
                (r) => s.setJob(r.data?.job),
                false,
              )
            }
          >
            Conferir andamento
          </Button>
        </div>
      )}
    </>
  );
}

export type EquipmentProps = {
  profile: string;
  activation: string;
  connected: boolean;
  primaryInHeader?: boolean;
  credentialsPage?: boolean;
  groupsPage?: boolean;
  trashPage?: boolean;
  pppPage?: boolean;
  addPage?: boolean;
  reloadTick?: number;
  editRequest?: { id: string; seq: number };
  onAdd?: () => void;
  onAddBack?: () => void;
  onTotal?: (context: string, total: number) => void;
  targetID?: string;
  onSelect?: (id: string) => void;
  onDetailChange?: (open: boolean) => void;
  onBackReady?: (back?: () => void) => void;
  onBlockedChange?: (blocked: boolean) => void;
};

export function Equipment(props: EquipmentProps) {
  const external = useContext(SessionRoute);
  const [localSession, setLocalSession] = useState<SessionRouteTarget>();
  return (
    <SessionRoute.Provider
      value={
        external || {
          active: !!localSession,
          target: localSession,
          open: setLocalSession,
          back: () => setLocalSession(undefined),
          leave: () => setLocalSession(undefined),
        }
      }
    >
      <EquipmentContext
        key={props.credentialsPage ? 'credentials' : 'equipment'}
        {...props}
      />
    </SessionRoute.Provider>
  );
}

function EquipmentContext(props: EquipmentProps) {
  const {
    profile,
    activation,
    connected,
    primaryInHeader = false,
    onBlockedChange,
  } = props;
  const adding = !!props.addPage;
  const [surface, setSurface] = useState<HTMLDivElement | null>(null);
  const returnFocus = useRef(false);
  useLayoutEffect(() => {
    if (adding || props.credentialsPage || !returnFocus.current) return;
    const trigger =
      surface?.querySelector<HTMLButtonElement>('[data-add-trigger]');
    if (trigger && !trigger.closest('[hidden]') && !trigger.disabled) {
      trigger.focus({ preventScroll: true });
      returnFocus.current = false;
    }
  }, [adding, props.credentialsPage, surface]);
  const s = useEquipmentState({
    ...props,
    addVisible: adding,
    inventoryNode: surface,
  });
  const ws = useWorkspace();
  const reload = s.reload;
  useEffect(() => {
    if (props.reloadTick) reload((n) => n + 1);
  }, [props.reloadTick, reload]);
  useEffect(() => {
    if (s.selected?.id && s.selected.name) {
      ws?.registerDeviceLabel?.(s.selected.id, s.selected.name);
    }
  }, [s.selected?.id, s.selected?.name, ws]);
  const openEditForId = s.setForm;
  const lastEditSeq = useRef(0);
  useEffect(() => {
    const req = props.editRequest;
    if (!req || req.seq === lastEditSeq.current) return;
    if (s.selected?.id === req.id && s.detailOpen) {
      lastEditSeq.current = req.seq;
      openEditForId(s.selected);
    }
  }, [props.editRequest, s.selected, s.detailOpen, openEditForId]);
  useEffect(() => {
    onBlockedChange?.(s.busy || s.job?.state === 'RUNNING');
    return () => onBlockedChange?.(false);
  }, [s.busy, s.job?.state, onBlockedChange]);
  const setTitle = useContext(DetailTitle);
  useLayoutEffect(() => {
    setTitle(
      !props.credentialsPage && s.detailOpen ? s.selected?.name || '' : '',
    );
    return () => setTitle('');
  }, [setTitle, props.credentialsPage, s.detailOpen, s.selected?.name]);
  if (!profile)
    return (
      <div className="empty-state">
        <h2>Selecione uma empresa</h2>
        <p>O inventário pertence à empresa ativa.</p>
      </div>
    );
  const locked = s.busy || !connected;
  const trustOpen = false;
  return (
    <EquipmentCapabilityBody
      s={s}
      profile={profile}
      activation={activation}
      connected={connected}
      primaryInHeader={primaryInHeader}
      credentialsPage={props.credentialsPage}
      groupsPage={props.groupsPage}
      trashPage={props.trashPage}
      pppPage={props.pppPage}
      addPage={adding}
      onAdd={props.onAdd}
      onAddBack={() => {
        returnFocus.current = true;
        props.onAddBack?.();
      }}
      setSurface={setSurface}
      locked={locked}
      trustOpen={trustOpen}
      onBackReady={props.onBackReady}
    />
  );
}

function EquipmentPPPBody(p: Parameters<typeof EquipmentCapabilityBody>[0]) {
  const { s, profile, activation, connected, locked, setSurface } = p;
  return (
    <div className="equipment-capability" ref={setSurface}>
      <EquipmentBanners s={s} locked={locked} trustOpen={p.trustOpen} />
      <PPPMenu
        profile={profile}
        activation={activation}
        devices={s.devices}
        available={connected && s.vault && !locked}
        openEquipment={s.openById}
      />
      <EquipmentJobProgress s={s} profile={profile} activation={activation} />
      <EquipmentDialogs {...p} />
    </div>
  );
}
