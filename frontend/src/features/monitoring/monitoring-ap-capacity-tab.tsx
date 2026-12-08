import { useState } from 'react';
import {
  monitoringSeriesAPI,
  type MonitoringAPCapacityData,
  type MonitoringWindow,
} from '../../platform/wails/monitoring';
import { useScreenRead } from '../../shared/hooks/use-screen-read';
import { DataBlock } from '../../shared/ui/DataBlock';
import { DataTable } from '../../shared/ui/DataTable';
import { KeyValues } from '../../shared/ui/KeyValues';
import { MonitoringSeriesCard } from './monitoring-series-card';
import {
  formatMbps,
  formatPtNum,
  type ActiveChartRange,
} from './monitoring-series-format';

type Props = {
  profile: string;
  activation: string;
  deviceId: string;
  onActiveRange?: (range: ActiveChartRange) => void;
  onOpenLog?: () => void;
};

function formatSignal(sig?: number) {
  if (sig == null) return '—';
  const text = `${formatPtNum(sig, 0)} dBm`;
  if (sig <= -75) return <span className="st-off">{text}</span>;
  if (sig <= -70) return <span className="st-aviso">{text}</span>;
  return text;
}

function formatModPair(tx?: number, rx?: number): string {
  if (tx == null && rx == null) return '—';
  const a = tx != null ? formatPtNum(tx, 0) : '—';
  const b = rx != null ? formatPtNum(rx, 0) : '—';
  return `${a} / ${b} Mbps`;
}

function formatUsageNode(usagePct?: number) {
  if (usagePct == null) return '—';
  const text = `${formatPtNum(usagePct, 0)} %`;
  if (usagePct >= 70) return <span className="st-aviso">{text}</span>;
  return text;
}

function CapacityKPIBlock({ data }: { data: MonitoringAPCapacityData }) {
  if (!data.supported) {
    return (
      <DataBlock
        title="Capacidade agora"
        source="coleta local"
        age="a cada 2 s"
        data={{
          state: 'ready',
          content: (
            <p className="muted">
              — ·{' '}
              {data.unsupported_reason ||
                'Esta versão/família ainda não é lida continuamente'}
            </p>
          ),
        }}
      />
    );
  }
  const usageNode = formatUsageNode(data.peak_usage_pct);
  const headroomText =
    data.headroom_clients != null
      ? `cerca de ${data.headroom_clients} clientes no perfil atual`
      : '—';
  return (
    <DataBlock
      title="Capacidade agora"
      source="coleta local"
      age="a cada 2 s"
      data={{
        state: 'ready',
        content: (
          <>
            <KeyValues
              rows={[
                [
                  'Vazão agora · p95 do período',
                  `${formatMbps(data.throughput_now_mbps)} · ${formatMbps(data.throughput_p95_mbps)}`,
                ],
                [
                  'Capacidade estimada do setor',
                  formatMbps(data.capacity_est_mbps),
                ],
                ['Uso no pico', usageNode],
                [
                  'Ocupação do ar (CCQ ponderado)',
                  data.airtime_pct != null
                    ? `${formatPtNum(data.airtime_pct, 0)} %`
                    : '—',
                ],
                ['Clientes agora', String(data.clients_now)],
                ['Ainda cabem (estimativa)', headroomText],
              ]}
            />
            <details>
              <summary>Como calculamos</summary>
              <p className="muted">
                Capacidade estimada = taxa média de modulação dos clientes
                ponderada pelo tráfego × eficiência do canal (
                {data.channel_width_mhz} MHz, {formatPtNum(data.efficiency, 2)}{' '}
                medido). Ainda cabem = (80 % da capacidade − p95 do período) ÷
                consumo médio por cliente no pico. É estimativa: muda com sinal,
                ruído e perfil de uso.
              </p>
            </details>
          </>
        ),
      }}
    />
  );
}

function AirtimeClientsBlock({ data }: { data: MonitoringAPCapacityData }) {
  return (
    <DataBlock
      title="Clientes por uso do ar"
      source="AP › registration table"
      age="a cada 2 s"
      data={{
        state: data.clients.length ? 'ready' : 'empty',
        message: 'Nenhum cliente com medição recente no AP.',
        content: (
          <>
            <DataTable tableId="mon-ap-cap-clients">
              <thead>
                <tr>
                  <th>Cliente</th>
                  <th>Sinal</th>
                  <th>Taxa TX / RX</th>
                  <th>Vazão no pico</th>
                  <th>Parte do ar (estimada)</th>
                </tr>
              </thead>
              <tbody>
                {data.clients.map((c) => (
                  <tr key={`${c.interface}-${c.mac}`}>
                    <td>{c.login || c.mac}</td>
                    <td>{formatSignal(c.signal_dbm)}</td>
                    <td>{formatModPair(c.tx_mod_mbps, c.rx_mod_mbps)}</td>
                    <td>{formatMbps(c.peak_24h_mbps)}</td>
                    <td>
                      {c.airtime_pct != null ? (
                        <span
                          className={c.airtime_pct >= 15 ? 'st-off' : undefined}
                        >
                          {formatPtNum(c.airtime_pct, 0)} %
                        </span>
                      ) : (
                        '—'
                      )}
                    </td>
                  </tr>
                ))}
              </tbody>
            </DataTable>
            <p className="muted">
              Cliente com taxa baixa ocupa mais tempo de ar para a mesma vazão:
              arrumar o enlace dele libera o setor.
            </p>
          </>
        ),
      }}
    />
  );
}

export function MonitoringAPCapacityTab({
  profile,
  activation,
  deviceId,
  onActiveRange,
  onOpenLog,
}: Props) {
  const [host, setHost] = useState<HTMLDivElement | null>(null);
  const [span, setSpan] = useState<MonitoringWindow>('24h');
  const [result, setResult] = useState<{
    code: string;
    data?: MonitoringAPCapacityData;
  }>();
  const [retryTick, setRetryTick] = useState(0);

  useScreenRead({
    doc: host?.ownerDocument,
    enabled: Boolean(profile && deviceId),
    scope: `mapcap|${profile}|${activation}|${deviceId}|${span}|${retryTick}`,
    cadence: 2000,
    read: async (current) => {
      try {
        const res = await monitoringSeriesAPI.apCapacity(
          profile,
          activation,
          deviceId,
          span,
        );
        if (current()) setResult(res);
      } catch {
        if (current()) setResult({ code: 'SERVICE_UNAVAILABLE' });
      }
    },
  });

  let kpiSection: React.ReactNode;
  if (!result) {
    kpiSection = (
      <DataBlock
        title="Capacidade agora"
        source="coleta local"
        age="a cada 2 s"
        data={{ state: 'loading' }}
      />
    );
  } else if (result.code !== 'OK' || !result.data) {
    kpiSection = (
      <DataBlock
        title="Capacidade agora"
        source="coleta local"
        data={{
          state: 'failed',
          reason: 'Não foi possível calcular a capacidade do AP.',
          technical: result.code,
          retry: () => setRetryTick((n) => n + 1),
        }}
      />
    );
  } else {
    kpiSection = (
      <>
        <CapacityKPIBlock data={result.data} />
        <div className="sp10" />
        <AirtimeClientsBlock data={result.data} />
      </>
    );
  }

  return (
    <div ref={setHost}>
      <MonitoringSeriesCard
        profile={profile}
        activation={activation}
        deviceId={deviceId}
        kind="ap_capacity"
        title="Vazão do setor × capacidade estimada"
        onActiveRange={(r) => {
          setSpan(r.window);
          onActiveRange?.(r);
        }}
        onOpenLog={onOpenLog}
      />
      <div className="sp10" />
      {kpiSection}
    </div>
  );
}
