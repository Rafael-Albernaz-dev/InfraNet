import {
  useSessionRegistration,
  type RegistrationSource,
} from './use-session-registration';

import type { ReactNode } from 'react';
import { type PPRow } from '../../platform/wails/presentation';
import type { PPObservation } from '../../platform/wails/pppoe-types';
import { DeviceLink } from '../../shared/ui/ResourceLink';
import { DataBlock } from '../../shared/ui/DataBlock';
import { KeyValues } from '../../shared/ui/KeyValues';
import { Button } from '../../shared/ui/Button';
import { FieldValue } from '../../shared/format/field-value';
import type { Device } from '../equipment/equipment-api';
import { readingAge } from '../equipment/equipment-reading-format';
import {
  exactRate,
  formatDate,
  uptimeTitle,
} from '../equipment/network-format';
import { formatPPUptime } from '../equipment/pppoe-format';
import { OfflineEvidence } from './pppoe-context';
import {
  appliedSpeed,
  planDiffers,
  registrationClient,
  registrationPlan,
} from './pppoe-plan';
import { SessionStateBadge } from './ppp-wallet-ui';

const UNKNOWN = 'Não informado nesta leitura';
const NOT_COLLECTED = 'O app ainda não coleta este dado';

type InfoRows = [string, ReactNode][];

function formatDuplication(count: number): ReactNode {
  if (count > 1) return <span className="st-off">{count} sessões</span>;
  if (count === 1) return 'Sem duplicidade';
  return UNKNOWN;
}

function formatServiceVlan(selected: PPRow): string {
  const c = selected.context;
  if (!c || (!c.service && c.vlan === undefined)) return UNKNOWN;
  return `${c.service || '—'} · ${c.vlan ?? '—'}`;
}

function concentratorCell(
  device: Device,
  openEquipment?: (id: string) => void,
): ReactNode {
  if (!openEquipment) return device.name;
  return (
    <DeviceLink
      id={device.id}
      name={device.name}
      device={{
        id: device.id,
        name: device.name,
        address: device.address,
        role: device.role,
        revision: device.revision,
        active: device.active,
        note: device.note,
        inMaintenance: Boolean(device.maintenance),
      }}
      onOpen={openEquipment}
    />
  );
}

function sessionTimingRow(selected: PPRow): [string, ReactNode] {
  const offline = selected.state === 'OFFLINE';
  return [
    offline ? 'Desconectou em' : 'Conectado há',
    <span key="up" title={uptimeTitle(selected.uptime)}>
      {offline
        ? formatDate(selected.absent_end || '')
        : formatPPUptime(selected.uptime)}
    </span>,
  ];
}

export function SessionCoreBlock(p: {
  selected: PPRow;
  current: PPObservation;
  device: Device;
  fastTrack?: number;
  openEquipment?: (id: string) => void;
}) {
  const { selected, current, device, openEquipment } = p;
  const offline = selected.state === 'OFFLINE';
  const rows: InfoRows = [
    [
      'Estado',
      <SessionStateBadge
        key="st"
        state={selected.state || 'ONLINE'}
        absentEnd={selected.absent_end}
        blocked={selected.blocked}
      />,
    ],
    sessionTimingRow(selected),
    ...(offline
      ? ([
          ['Duração da última sessão', formatPPUptime(selected.uptime)],
        ] as InfoRows)
      : []),
    ['IP', selected.address || UNKNOWN],
    ['Caller ID', selected.caller_id || UNKNOWN],
    ['Concentrador', concentratorCell(device, openEquipment)],
    ['Serviço · VLAN', formatServiceVlan(selected)],
    ['Duplicidade', formatDuplication(selected.duplicates)],
  ];
  return (
    <DataBlock
      title="Sessão"
      source={`SSH (${device.name})`}
      age={readingAge(current.provenance.ended_at)}
      data={{
        state: 'ready',
        content: (
          <>
            <KeyValues rows={rows} />
            {offline && <OfflineEvidence row={selected} />}
          </>
        ),
      }}
    />
  );
}

function planLimitCell(selected: PPRow, fastTrack?: number): ReactNode {
  const c = selected.context;
  const associated = c?.association === 'associated';
  const limits = associated ? appliedSpeed(c) : UNKNOWN;
  const title =
    associated && c
      ? `${exactRate(c.download_limit)} download / ${exactRate(c.upload_limit)} upload`
      : undefined;
  return (
    <span className={planDiffers(c) ? 'diverge' : undefined} title={title}>
      {limits}
      {planDiffers(c) && ' · diferente do plano'}
      {fastTrack !== undefined && fastTrack > 0 && (
        <small className="cell-sub">limite lido, não garantido</small>
      )}
    </span>
  );
}

function registrationRows(selected: PPRow): InfoRows {
  const current = selected.context;
  const state = current?.secret_state;
  const profile = current?.profile || selected.catalog_profile || UNKNOWN;
  const labels: Record<string, string> = {
    active: 'Ativo',
    disabled: 'Desativado',
  };
  return [
    ['Perfil PPP', profile],
    ['Pool', <FieldValue key="pool" reason={NOT_COLLECTED} />],
    [
      'Autenticação',
      selected.encoding || <FieldValue reason={NOT_COLLECTED} />,
    ],
    ['Cadastro no roteador', labels[state || ''] || '—'],
  ];
}

export function SessionPlanBlock(p: {
  source?: RegistrationSource;
  selected: PPRow;
  current: PPObservation;
  fastTrack?: number;
  registration?: boolean;
  onRegistration?: () => void;
}) {
  const { current, fastTrack } = p;
  const [selected, setRoot] = useSessionRegistration(
    p.selected,
    current.observation_id,
    p.source,
  );
  const c = selected.context;
  const rows: InfoRows = [
    ['Cliente', registrationClient(selected)],
    ['Plano (cadastro PPP)', registrationPlan(selected)],
    ['Limite aplicado agora', planLimitCell(selected, fastTrack)],
    ...(p.registration ? registrationRows(selected) : []),
    [
      'Situação',
      selected.blocked ? (
        <span className="st-off">Bloqueado</span>
      ) : (
        <span className="st-on">Liberado</span>
      ),
    ],
  ];
  return (
    <DataBlock
      rootRef={setRoot}
      title={p.registration ? 'Plano e cadastro' : 'Plano'}
      source="SSH · cadastro local do roteador"
      actions={
        p.onRegistration && (
          <Button onClick={p.onRegistration}>Ver cadastro</Button>
        )
      }
      age={readingAge(current.provenance.ended_at)}
      data={{
        state: 'ready',
        content: (
          <>
            <KeyValues rows={rows} />
            {!c &&
              !selected.catalog_missing &&
              !selected.catalog_ambiguous &&
              current.context_omitted && (
                <p className="muted">
                  {selected.catalog_profile
                    ? 'Contexto do túnel não incluído por limite nesta leitura.'
                    : 'Contexto não incluído por limite. VLAN, IPv6 e plano indisponíveis nesta leitura.'}
                </p>
              )}
          </>
        ),
      }}
    />
  );
}
