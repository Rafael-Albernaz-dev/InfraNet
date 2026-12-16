import { enlaceSignalPair } from './enlace-signal-values';
import { useEffect, useState, type ReactNode } from 'react';
import { Button } from '../../shared/ui/Button';
import { DataBlock } from '../../shared/ui/DataBlock';
import { KeyValues } from '../../shared/ui/KeyValues';
import { equipmentAPI, type Device } from '../equipment/equipment-api';
import type { EnlaceView } from '../equipment/radio-api';
import { formatMetric } from '../equipment/network-format';
import { useScreenRead } from '../../shared/hooks/use-screen-read';
import { radioAPI, type RadioReading } from '../equipment/radio-api';
import { FieldValue } from '../../shared/format/field-value';
import {
  primaryRadioInterface,
  radioMetric,
  radioRatePair,
} from './radio-table-format';
import type { RadioLinkPanelProps } from './radio-link-props';
import { DropCPELink } from './drop-cpe-link';
import { SwitchCPELogin } from './cpe-switch-login';
import { enlaceFailureMessage } from './enlace-failure-message';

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
      age="a cada 2 s"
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
  if (!view.link) return 'Visto no ' + apName;
  return view.link.origin === 'mac'
    ? 'CPE vinculada pelo MAC'
    : 'CPE vinculada';
}

function useStationReading(panel: RadioLinkPanelProps, id?: string) {
  const { profile, activation } = panel;
  const [root, setRoot] = useState<HTMLElement | null>(null);
  const [saved, setSaved] = useState<{
    scope: string;
    reading: RadioReading;
  }>();
  const scope = JSON.stringify([profile, activation, id]);
  useScreenRead({
    doc: root?.ownerDocument,
    enabled: !!id,
    scope,
    cadence: 2000,
    retryAfterTimeout: true,
    read: async (current) => {
      if (!id) return;
      const reply = await radioAPI
        .current(profile, activation, id)
        .catch(() => undefined);
      if (!current()) return;
      const reading = reply?.data?.reading;
      if (
        reply?.code !== 'OK' ||
        reply.profile_id !== profile ||
        reply.activation_id !== activation ||
        !reading?.compatible ||
        reading.device_id !== id
      ) {
        setSaved(undefined);
        return;
      }
      setSaved({ scope, reading });
    },
  });
  return {
    setRoot,
    reading: saved?.scope === scope ? saved.reading : undefined,
  };
}
function stationChannel(reading?: RadioReading) {
  const freq = radioMetric(reading?.metrics ?? [], 'frequency');
  return (
    primaryRadioInterface(reading?.interfaces ?? [])?.channel ||
    (freq && formatMetric(freq.value, freq.unit))
  );
}

function stationMetrics(
  view: EnlaceView,
  reading?: RadioReading,
): [string, ReactNode][] {
  const ap = view.station?.metrics || [];
  const metrics = reading?.metrics ?? [];
  const ccq =
    radioMetric(metrics, 'ccq') ??
    radioMetric(metrics, 'ccq_tx') ??
    radioMetric(ap, 'ccq_tx') ??
    radioMetric(ap, 'ccq');
  const rate = radioRatePair(metrics);
  const rates = rate === missing ? radioRatePair(ap) : rate;
  const signal = enlaceSignalPair(view, view.link);
  const rows: [string, ReactNode][] = [
    [
      'Sinal (TX/RX)',
      signal === '—' ? (
        <FieldValue reason="Sinal ausente na leitura do AP" />
      ) : (
        signal
      ),
    ],
    [
      'CCQ',
      <FieldValue
        value={ccq && formatMetric(ccq.value, ccq.unit)}
        reason="CCQ ausente na leitura"
      />,
    ],
    [
      'Taxas (TX/RX)',
      <FieldValue
        value={rates === missing ? undefined : rates}
        reason="Taxas ausentes na leitura"
      />,
    ],
  ];
  if (view.link)
    rows.push(
      [
        'Canal',
        <FieldValue
          value={stationChannel(reading)}
          reason="Canal ausente na leitura da CPE"
        />,
      ],
      [
        'LAN',
        <FieldValue
          value={reading?.lan}
          reason="Velocidade e duplex ausentes na leitura da CPE"
        />,
      ],
    );
  return rows;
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
        <p role="alert">{enlaceFailureMessage(view.reason)}</p>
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
  const { setRoot, reading } = useStationReading(panel, link?.cpe_id);
  if (!link) return null;
  const open = () => panel.onOpenEquipment?.(link.cpe_id);
  const incompatible = view.state === 'incompatible';
  return (
    <div ref={setRoot}>
      <KeyValues
        rows={[
          ['CPE', cpe?.name || 'Equipamento vinculado'],
          ['AP', apName],
          ['Prova', stationLinkEvidence(link, incompatible)],
          ...stationMetrics(view, reading),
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
    </div>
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
