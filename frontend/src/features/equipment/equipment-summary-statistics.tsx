import { Button } from '../../shared/ui/Button';
import { useState } from 'react';
import { useOwnerDocument } from '../../shared/hooks/use-owner-document';
import { useScreenRead } from '../../shared/hooks/use-screen-read';
import { FieldValue } from '../../shared/format/field-value';
import type { Device } from './equipment-api';
import type { PPPSummary } from '../../platform/wails/ppp-catalog';
import { pppCatalogAPI } from '../../platform/wails/presentation';
import { KeyValues } from '../../shared/ui/KeyValues';
import { DataBlock, type DataState } from '../../shared/ui/DataBlock';
import { EquipmentSummaryRestarts } from './equipment-summary-restarts';
type Input = { profile: string; activation: string; device: Device };
function usePPPSummary(p: Input) {
  const [doc, attachRoot] = useOwnerDocument();
  const [state, setState] = useState<{
    key: string;
    value?: PPPSummary;
    error?: string;
  }>();
  const { profile, activation, device } = p;
  const key = JSON.stringify([profile, activation, device.id, device.revision]);
  const { retry } = useScreenRead({
    doc,
    enabled: Boolean(profile),
    scope: key,
    cadence: 2000,
    read: async (current) => {
      try {
        const r = await pppCatalogAPI.summary(profile, activation, device.id);
        if (!current()) return;
        if (
          r.code !== 'OK' ||
          r.profile_id !== profile ||
          r.activation_id !== activation
        )
          setState({ key, error: 'Falhou a leitura salva' });
        else setState({ key, value: r.data?.summary });
      } catch {
        if (current()) setState({ key, error: 'Serviço indisponível' });
      }
    },
  });
  return {
    state: state?.key === key ? state : undefined,
    retry,
    attachRoot,
  };
}
function summaryData(
  s: ReturnType<typeof usePPPSummary>,
  content: React.ReactNode,
): DataState {
  if (!s.state) return { state: 'loading' };
  if (s.state.error)
    return {
      state: 'failed',
      reason: s.state.error,
      technical: 'Projeção local indisponível',
      retry: s.retry,
    };
  if (!s.state.value) return { state: 'unread', action: s.retry };
  return { state: 'ready', content };
}
export function EquipmentSummaryStatistics(
  p: Input & {
    onSessions?: () => void;
    onServers?: () => void;
    onCatalog?: () => void;
    onHistory?: () => void;
    onPlans?: () => void;
    pools?: React.ReactNode;
    configuration?: React.ReactNode;
  },
) {
  const s = usePPPSummary(p);
  const value = s.state?.value;
  const clients = clientValues(value, p);
  const servers = serverValues(value);
  return (
    <>
      <DataBlock
        rootRef={s.attachRoot}
        title="Clientes"
        source="SSH"
        actions={
          value &&
          p.onSessions && <Button onClick={p.onSessions}>Ver sessões</Button>
        }
        data={summaryData(s, clients)}
      />
      {p.pools}
      <EquipmentSummaryRestarts {...p} />
      {p.configuration}
      <DataBlock
        title="Servidores PPPoE"
        source="SSH"
        actions={
          value &&
          p.onServers && <Button onClick={p.onServers}>Ver servidores</Button>
        }
        data={summaryData(s, servers)}
      />
    </>
  );
}

function linkedCount(value: number | undefined, open?: () => void) {
  if (value === undefined)
    return <FieldValue reason="Não informado nesta leitura" />;
  return open ? (
    <Button className="link-control" onClick={open}>
      {value}
    </Button>
  ) : (
    value
  );
}

function clientValues(
  value: PPPSummary | undefined,
  actions: {
    onSessions?: () => void;
    onCatalog?: () => void;
    onHistory?: () => void;
    onPlans?: () => void;
  },
) {
  const missing = <FieldValue reason="Não informado nesta leitura" />;
  const blocked =
    value?.blocked === undefined ? (
      missing
    ) : (
      <>
        {value.blocked} <small className="muted">entre os cadastros</small>
      </>
    );
  return (
    <KeyValues
      rows={[
        ['Cadastros', linkedCount(value?.wallet, actions.onCatalog)],
        [
          'Online',
          <span className="st-on">
            {linkedCount(value?.online, actions.onSessions)}
          </span>,
        ],
        [
          'Offline',
          <span className="st-off">
            {linkedCount(value?.offline, actions.onSessions)}
          </span>,
        ],
        ['Sem sessão vista', value?.never_seen ?? missing],
        ['Bloqueados', blocked],
        ['Quedas hoje', linkedCount(value?.drops_today, actions.onHistory)],
        ['Planos em uso', linkedCount(value?.plans, actions.onPlans)],
      ]}
    />
  );
}

function serverValues(value: PPPSummary | undefined) {
  return (
    <KeyValues
      rows={[
        ['Serviços', value?.servers ?? 'Não informado nesta leitura'],
        ['Inválidos', value?.invalid_servers ?? 'Não informado nesta leitura'],
        [
          'Com queda agora',
          value?.falling_servers ?? 'Não informado nesta leitura',
        ],
        [
          'Sem AP ligado',
          value?.unlinked_servers ?? 'Não informado nesta leitura',
        ],
      ]}
    />
  );
}
