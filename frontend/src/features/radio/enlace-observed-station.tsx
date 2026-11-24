import { useEffect, useState, type ReactNode } from 'react';
import { Button } from '../../shared/ui/Button';
import { DataBlock } from '../../shared/ui/DataBlock';
import { KeyValues } from '../../shared/ui/KeyValues';
import {
  equipmentAPI,
  equipmentMessage,
  type Device,
} from '../equipment/equipment-api';
import type { EnlaceView } from '../equipment/radio-api';
import { formatMetric } from '../equipment/network-format';
import { radioMetric, radioRatePair } from './radio-table-format';
import type { RadioLinkPanelProps } from './radio-link-props';
import { DropCPELink } from './drop-cpe-link';
import { SwitchCPELogin } from './cpe-switch-login';

type Props = {
  view: EnlaceView;
  panel: RadioLinkPanelProps;
  refresh: () => void;
  children: ReactNode;
};
const missing = 'Não informado nesta leitura';

function useEnlaceDevice(panel: RadioLinkPanelProps, id?: string) {
  const { profile, activation } = panel;
  const [device, setDevice] = useState<Device>();
  useEffect(() => {
    if (!id) return;
    let alive = true;
    void equipmentAPI
      .get(profile, activation, id)
      .then((r) => {
        if (
          alive &&
          r.code === 'OK' &&
          r.profile_id === profile &&
          r.activation_id === activation
        )
          setDevice(r.data?.device);
      })
      .catch(() => {});
    return () => {
      alive = false;
    };
  }, [profile, activation, id]);
  return device?.id === id ? device : undefined;
}

export function EnlaceObservedStation(p: Props) {
  const { view, panel } = p;
  const choice = view.choices?.[0];
  const apID = view.link?.ap_id || choice?.ap_id;
  const ap = useEnlaceDevice(panel, apID);
  const apName = ap?.name || choice?.name || 'AP';
  return (
    <DataBlock
      title={stationTitle(view, apName)}
      source={`SSH (${apName})`}
      age="a cada 60 s"
      data={{
        state: 'ready',
        content: view.link ? (
          <LinkedStation {...p} apName={apName} />
        ) : (
          <UnlinkedStation {...p} ap={apID} />
        ),
      }}
    />
  );
}

function stationTitle(view: EnlaceView, apName: string) {
  if (!view.link) return 'Visto no AP ' + apName;
  return view.link.origin === 'mac'
    ? 'CPE vinculada pelo MAC'
    : 'CPE vinculada';
}

function stationMetrics(view: EnlaceView): [string, string][] {
  const metrics = view.station?.metrics || [];
  const signal = radioMetric(metrics, 'signal');
  const ccq = radioMetric(metrics, 'ccq_tx');
  return [
    [
      'Sinal · CCQ',
      [
        signal
          ? formatMetric(signal.value, signal.unit)
          : view.choices?.[0]?.signal || missing,
        ccq ? formatMetric(ccq.value, ccq.unit) : missing,
      ].join(' · '),
    ],
    ['Taxas (TX/RX)', radioRatePair(metrics)],
  ];
}

function UnlinkedStation({
  panel,
  view,
  children,
  ap,
}: Props & { ap?: string }) {
  return (
    <>
      <KeyValues
        rows={[
          [
            'MAC no AP',
            <>
              {view.station?.mac || view.mac || missing} ·{' '}
              <strong className="st-on">é o caller-id desta sessão</strong>
            </>,
          ],
          ...stationMetrics(view),
          ['CPE', 'Sem vínculo'],
        ]}
      />
      {view.state === 'failed' && view.reason && (
        <p role="alert">{equipmentMessage(view.reason)}</p>
      )}
      <div className="actions">
        {children}
        {ap && (
          <Button
            disabled={!panel.onOpenEquipment}
            onClick={() => panel.onOpenEquipment?.(ap)}
          >
            Abrir no AP
          </Button>
        )}
      </div>
      <p className="muted">
        O app entra na antena pelo IP desta sessão e só vincula se o MAC da WLAN
        conferir.
      </p>
    </>
  );
}

function LinkedStation({
  view,
  panel,
  refresh,
  apName,
}: Props & { apName: string }) {
  const [operation, setOperation] = useState('');
  const [switching, setSwitching] = useState(false);
  const link = view.link;
  const cpe = useEnlaceDevice(panel, link?.cpe_id);
  if (!link) return null;
  const open = () => panel.onOpenEquipment?.(link.cpe_id);
  const incompatible = view.state === 'incompatible';
  return (
    <>
      <KeyValues
        rows={[
          ['CPE', cpe?.name || 'Equipamento vinculado'],
          ['AP', apName],
          ['Prova', stationLinkEvidence(link, incompatible)],
          ...stationMetrics(view),
        ]}
      />
      <div className="actions">
        <Button kind="primary" onClick={open} disabled={!panel.onOpenEquipment}>
          Abrir a CPE
        </Button>
        {incompatible && (
          <Button
            onClick={() => setSwitching(true)}
            disabled={panel.blocked || !cpe}
          >
            Trocar login
          </Button>
        )}
        <Button
          disabled={panel.blocked || !cpe}
          onClick={() => setOperation(crypto.randomUUID())}
        >
          Desvincular
        </Button>
      </div>
      {switching && cpe && (
        <SwitchCPELogin
          target={{
            profile: panel.profile,
            activation: panel.activation,
            revision: cpe.revision,
            onLinked: refresh,
          }}
          link={link}
          close={() => setSwitching(false)}
        />
      )}
      {operation && cpe && (
        <DropCPELink
          target={{
            profile: panel.profile,
            activation: panel.activation,
            revision: cpe.revision,
            openEquipment: panel.onOpenEquipment,
            onDropped: refresh,
          }}
          link={link}
          operation={operation}
          close={() => setOperation('')}
        />
      )}
    </>
  );
}

function stationLinkEvidence(
  link: NonNullable<EnlaceView['link']>,
  incompatible: boolean,
) {
  if (incompatible) return 'Vínculo incompatível';
  const proof =
    link.evidence === 'Registration e caller-id'
      ? 'MAC no AP = caller-id'
      : link.evidence || 'MAC confirmado';
  return proof + ' · ' + link.mac;
}
